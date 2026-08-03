# CLI Wiring Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Wire the Azure provider and AST→KQL compiler into `cmd/cyphercloud` so `query`/`shell`/`web`
actually execute against real Azure resources, closing out all five sub-projects of the
CypherCloud rewrite.

**Architecture:** A new `pkg/executor` package orchestrates parse→resolve-scope→compile→execute→
shape-results, sitting above `pkg/core` and `pkg/compiler/kql` (avoiding the import cycle either
of those importing the other would create). `pkg/compiler/kql.Compile` gains a `QueryShape` return
value describing the MATCH pattern's nodes/relationships, letting `pkg/executor` reconstruct a real
`core.Graph` from flat KQL result rows via hidden `__shape_<var>_id`/`__shape_<var>_name` columns.
`pkg/core.QueryExecutor` (singleton, `sync.Once`, a pre-existing double-provider-construction bug)
is deleted. `cmd/cyphercloud` gains `--cloud`/`--profile` flags and two `config` subcommands.

**Tech Stack:** Go 1.25, existing `pkg/core`/`pkg/provider`/`pkg/provider/azure`/`pkg/compiler/kql`/
`pkg/config`/`cmd/cyphercloud` (cobra, gin, readline).

## Global Constraints

- Go module: `github.com/TrimTechBr/cyphercloud` (go 1.25.0).
- `pkg/executor` imports `pkg/core`, `pkg/provider`, `pkg/compiler/kql`, `pkg/config`. Nothing
  imports `pkg/executor` except `cmd/cyphercloud`.
- `pkg/core.QueryExecutor`, `NewQueryExecutor`, `Execute`, `GetQueryExecutorInstance`, and the vars
  `Namespace`, `KubeContext`, `AllNamespaces` are deleted. `pkg/core.QueryResult`, `Graph`, `Node`,
  `Edge` stay.
- `--dry-run`/`DryRun` (`root.go`, `api.go`'s `handleGetConfig`/`handleSetConfig`) is **not**
  touched in this plan — `web/src/components/QueryInput.tsx` actively fetches/toggles it via
  `GET`/`POST /api/config`; removing it would break a real, working frontend UI element for no
  benefit this plan needs.
- `core.NoColor`, `core.LogLevel`, `core.OutputFormat`, `core.CleanOutput` are untouched — they're
  generic CLI output/formatting state, not Kubernetes-specific.
- Every existing `return_test.go`/`relationships_test.go`/`match_test.go` exact-string assertion
  in `pkg/compiler/kql` must still pass unmodified in content (only call-site signatures change
  where noted) — this plan extends that package, it does not change its already-verified output
  for existing test cases.
- No mutation of any Azure resource anywhere — read-only, consistent with the whole project.

---

## File Structure

```
pkg/executor/
  executor.go       # Executor struct, New(), Execute()
  result.go         # buildQueryResult (Graph reconstruction from QueryShape + rows)
  executor_test.go
  result_test.go

pkg/compiler/kql/
  shape.go          # NEW: NodeShape, RelationshipShape, QueryShape
  compiler.go        # MODIFIED: Compile/compileMatchClause return QueryShape too
  return.go          # MODIFIED: compileReturnClause takes []NodeShape, injects shape columns
  shape_test.go       # NEW: shape-column injection + QueryShape-building tests
  compiler_test.go    # MODIFIED: existing tests updated for the 3-value Compile() return
  return_test.go      # MODIFIED: existing tests updated for the 2-arg compileReturnClause

pkg/config/
  path.go           # NEW: GlobalConfigPath
  write.go          # NEW: SetCurrent, SetProfile
  path_test.go
  write_test.go

cmd/cyphercloud/
  root.go           # MODIFIED: --cloud/--profile flags, remove -n/-A/--context
  api.go            # MODIFIED: newProvider -> newExecutor, handleQuery takes an *executor.Executor
  query.go          # MODIFIED: use newExecutor
  shell.go          # MODIFIED: use newExecutor, remove \n command + getCurrentContext machinery
  web.go            # MODIFIED: build one executor, pass into setupAPIRoutes
  config.go         # NEW: `config set-cloud`/`set-profile` subcommands
```

Every Bash command below must be run with Go on PATH — this environment does not have it there by
default:

```bash
export PATH="/c/Program Files/Go/bin:$PATH"
```

---

## Task 1: `pkg/config` — `GlobalConfigPath`, `SetCurrent`, `SetProfile`

**Files:**
- Create: `pkg/config/path.go`
- Create: `pkg/config/write.go`
- Create: `pkg/config/path_test.go`
- Create: `pkg/config/write_test.go`

**Interfaces:**
- Consumes: `Config`, `CloudConfig`, `Load` (already exist in `config.go`, unmodified).
- Produces: `func GlobalConfigPath() (string, error)`, `func SetCurrent(path, cloud, profile string) error`, `func SetProfile(path, profile string) error`.

- [ ] **Step 1: Write the failing tests**

Create `pkg/config/path_test.go`:

```go
package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGlobalConfigPath_UsesHomeDir(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("no home directory available in this environment: %v", err)
	}
	got, err := GlobalConfigPath()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := filepath.Join(home, ".cyphercloud", "config")
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
```

Create `pkg/config/write_test.go`:

```go
package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetCurrent_CreatesFreshFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	if err := SetCurrent(path, "azure", "prod"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Current != "azure/prod" {
		t.Errorf("Current = %q, want %q", cfg.Current, "azure/prod")
	}
	if _, ok := cfg.Clouds["azure"]; !ok {
		t.Error("expected Clouds[\"azure\"] to exist")
	}
}

func TestSetCurrent_EmptyProfileUsesCloudDefaultProfile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	// Pre-seed a file declaring a default profile for "azure".
	seed := &Config{Clouds: map[string]CloudConfig{
		"azure": {DefaultProfile: "prod"},
	}}
	writeConfigForTest(t, path, seed)

	if err := SetCurrent(path, "azure", ""); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Current != "azure/prod" {
		t.Errorf("Current = %q, want %q", cfg.Current, "azure/prod")
	}
}

func TestSetCurrent_EmptyProfileFallsBackToLiteralDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	if err := SetCurrent(path, "azure", ""); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Current != "azure/default" {
		t.Errorf("Current = %q, want %q", cfg.Current, "azure/default")
	}
}

func TestSetCurrent_UpdatesExistingFilePreservingOtherClouds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	seed := &Config{
		Current: "azure/staging",
		Clouds: map[string]CloudConfig{
			"azure": {Profiles: map[string]ProfileConfig{
				"staging": {SubscriptionFilter: []string{"sub-1"}},
			}},
		},
	}
	writeConfigForTest(t, path, seed)

	if err := SetCurrent(path, "azure", "prod"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Current != "azure/prod" {
		t.Errorf("Current = %q, want %q", cfg.Current, "azure/prod")
	}
	if _, ok := cfg.Clouds["azure"].Profiles["staging"]; !ok {
		t.Error("expected the pre-existing \"staging\" profile to survive")
	}
}

func TestSetProfile_ChangesProfileKeepingCloud(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	seed := &Config{Current: "azure/staging"}
	writeConfigForTest(t, path, seed)

	if err := SetProfile(path, "prod"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Current != "azure/prod" {
		t.Errorf("Current = %q, want %q", cfg.Current, "azure/prod")
	}
}

func TestSetProfile_ErrorsWithNoCloudSetYet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	err := SetProfile(path, "prod")
	if err == nil {
		t.Fatal("expected error when no cloud is set yet, got nil")
	}
}

// writeConfigForTest marshals cfg to path as this package's own tests' fixture-setup helper --
// mirrors what SetCurrent/SetProfile will do internally, used here only to seed a starting file.
func writeConfigForTest(t *testing.T, path string, cfg *Config) {
	t.Helper()
	data, err := yamlMarshalForTest(cfg)
	if err != nil {
		t.Fatalf("marshaling seed config: %v", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("writing seed config: %v", err)
	}
}
```

Add this tiny import-only helper at the bottom of `write_test.go` (keeps `write_test.go`
self-contained without adding a `yaml` import to `config_test.go` or production code just for
test fixture setup):

```go
func yamlMarshalForTest(cfg *Config) ([]byte, error) {
	return yaml.Marshal(cfg)
}
```

This needs `"gopkg.in/yaml.v3"` imported in `write_test.go` alongside `"os"` and `"path/filepath"`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./pkg/config/... -run 'TestGlobalConfigPath|TestSetCurrent|TestSetProfile' -v`
Expected: FAIL (build fails — `GlobalConfigPath`, `SetCurrent`, `SetProfile` undefined)

- [ ] **Step 3: Implement `path.go`**

```go
package config

import (
	"os"
	"path/filepath"
)

// GlobalConfigPath returns the path to the user's global CypherCloud config file
// (<home>/.cyphercloud/config), resolving the home directory via os.UserHomeDir().
func GlobalConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".cyphercloud", "config"), nil
}
```

- [ ] **Step 4: Implement `write.go`**

```go
package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// SetCurrent loads the config at path (a missing file starts fresh, matching Load's own
// behavior), sets Current to "<cloud>/<profile>", ensures Clouds[cloud] exists, and writes the
// result back to path (creating parent directories as needed). An empty profile resolves via
// Clouds[cloud].DefaultProfile if the file already declares one, else the literal "default".
func SetCurrent(path, cloud, profile string) error {
	cfg, err := Load(path)
	if err != nil {
		return err
	}
	if cfg.Clouds == nil {
		cfg.Clouds = make(map[string]CloudConfig)
	}

	if profile == "" {
		if cc, ok := cfg.Clouds[cloud]; ok && cc.DefaultProfile != "" {
			profile = cc.DefaultProfile
		} else {
			profile = defaultProfileName
		}
	}

	cfg.Current = fmt.Sprintf("%s/%s", cloud, profile)
	if _, ok := cfg.Clouds[cloud]; !ok {
		cfg.Clouds[cloud] = CloudConfig{}
	}

	return writeConfig(path, cfg)
}

// SetProfile changes only the profile half of Current, keeping the existing cloud. Errors if
// Current has no cloud set yet -- there is nothing to attach the new profile to.
func SetProfile(path, profile string) error {
	cfg, err := Load(path)
	if err != nil {
		return err
	}
	if cfg.Current == "" {
		return fmt.Errorf("no cloud configured yet — run 'cyphercloud config set-cloud <cloud>' first")
	}
	cloud, _, err := splitCurrent(cfg.Current)
	if err != nil {
		return fmt.Errorf("config file %s: %w", path, err)
	}

	cfg.Current = fmt.Sprintf("%s/%s", cloud, profile)
	return writeConfig(path, cfg)
}

func writeConfig(path string, cfg *Config) error {
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("creating config directory %s: %w", dir, err)
		}
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("marshaling config: %w", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("writing config file %s: %w", path, err)
	}
	return nil
}
```

- [ ] **Step 5: Run tests to verify they pass**

Run: `go test ./pkg/config/... -v`
Expected: PASS (all tests in this package, old and new)

- [ ] **Step 6: Commit**

```bash
git add pkg/config/path.go pkg/config/write.go pkg/config/path_test.go pkg/config/write_test.go
git commit -m "feat(config): add GlobalConfigPath, SetCurrent, SetProfile"
```

---

## Task 2: `pkg/compiler/kql` — `QueryShape` and hidden shape columns

**Files:**
- Create: `pkg/compiler/kql/shape.go`
- Create: `pkg/compiler/kql/shape_test.go`
- Modify: `pkg/compiler/kql/return.go`
- Modify: `pkg/compiler/kql/return_test.go`
- Modify: `pkg/compiler/kql/compiler.go`
- Modify: `pkg/compiler/kql/compiler_test.go`

**Interfaces:**
- Consumes: everything already in `pkg/compiler/kql` (unmodified: `compileNodeStage`,
  `compileRelationship`, `compileKeyValuePair`, `compileInlineProperty` — none of these change
  signature).
- Produces: `type NodeShape struct{ Variable, Kind string }`, `type RelationshipShape struct{
  FromVariable, ToVariable, Kind string }`, `type QueryShape struct{ Nodes []NodeShape;
  Relationships []RelationshipShape }`, and the new signatures:
  `func Compile(ctx, ast, scope, resolver) (provider.CompiledQuery, QueryShape, error)`,
  `func compileReturnClause(rc *core.ReturnClause, nodes []NodeShape) (returnCompilation, error)`.

**Important:** `compileNodeStage` and `compileRelationship` (in `match.go`/`relationships.go`) are
**not modified** — this task deliberately avoids touching those already-reviewed functions or
their test files. `compileMatchClause` (in `compiler.go`) independently calls
`resolver.ResolveResourceType` a second time per node to build `QueryShape` — a cheap, pure
lookup (confirmed: no network call), not worth threading through the existing functions' return
values just to avoid one extra call.

- [ ] **Step 1: Write the failing tests**

Create `pkg/compiler/kql/shape_test.go`:

```go
package kql

import (
	"testing"

	"github.com/TrimTechBr/cyphercloud/pkg/core"
)

func TestCompileReturnClause_InjectsShapeColumnsForSingleNode(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}}
	nodes := []NodeShape{{Variable: "v", Kind: "Microsoft.Compute/virtualMachines"}}
	got, err := compileReturnClause(rc, nodes)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "project v_name = v.name, __shape_v_id = v.id, __shape_v_name = v.name"
	if got.Stage != want {
		t.Errorf("got %q, want %q", got.Stage, want)
	}
}

func TestCompileReturnClause_InjectsShapeColumnsForTwoNodes(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}, {JsonPath: "n.name"}}}
	nodes := []NodeShape{{Variable: "v"}, {Variable: "n"}}
	got, err := compileReturnClause(rc, nodes)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "project v_name = v.name, n_name = n.name, __shape_v_id = v.id, __shape_v_name = v.name, __shape_n_id = n.id, __shape_n_name = n.name"
	if got.Stage != want {
		t.Errorf("got %q, want %q", got.Stage, want)
	}
}

func TestCompileReturnClause_NoShapeColumnsForAggregate(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v", Aggregate: "COUNT"}}}
	nodes := []NodeShape{{Variable: "v"}}
	got, err := compileReturnClause(rc, nodes)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "summarize count = count()"
	if got.Stage != want {
		t.Errorf("got %q, want %q (aggregate queries must never get shape columns)", got.Stage, want)
	}
}

func TestCompile_ReturnsShapeForSingleNode(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}},
	}}
	resolver := &fakeResolver{types: map[string]string{"vm": "Microsoft.Compute/virtualMachines"}}
	_, shape, err := Compile(context.Background(), ast, provider.Scope{}, resolver)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(shape.Nodes) != 1 || shape.Nodes[0].Variable != "v" || shape.Nodes[0].Kind != "Microsoft.Compute/virtualMachines" {
		t.Errorf("shape.Nodes = %+v, want one NodeShape{Variable: v, Kind: Microsoft.Compute/virtualMachines}", shape.Nodes)
	}
	if len(shape.Relationships) != 0 {
		t.Errorf("shape.Relationships = %+v, want empty", shape.Relationships)
	}
}

func TestCompile_ReturnsShapeForKindlessNode(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "x"}}}},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "x.name"}}},
	}}
	_, shape, err := Compile(context.Background(), ast, provider.Scope{}, &fakeResolver{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(shape.Nodes) != 1 || shape.Nodes[0].Variable != "x" || shape.Nodes[0].Kind != "" {
		t.Errorf("shape.Nodes = %+v, want one NodeShape{Variable: x, Kind: \"\"}", shape.Nodes)
	}
}

func TestCompile_ReturnsShapeForRelationship(t *testing.T) {
	vNode := &core.NodePattern{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}
	nNode := &core.NodePattern{ResourceProperties: &core.ResourceProperties{Name: "n", Kind: "nic"}}
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{
			Nodes: []*core.NodePattern{vNode, nNode},
			Relationships: []*core.Relationship{{
				ResourceProperties: &core.ResourceProperties{Name: "r", Kind: "CONTAINS"},
				Direction:          core.Right,
				LeftNode:           vNode,
				RightNode:          nNode,
			}},
		},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}, {JsonPath: "n.name"}}},
	}}
	resolver := &fakeResolver{types: map[string]string{
		"vm":  "Microsoft.Compute/virtualMachines",
		"nic": "Microsoft.Network/networkInterfaces",
	}}
	_, shape, err := Compile(context.Background(), ast, provider.Scope{}, resolver)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(shape.Nodes) != 2 {
		t.Fatalf("shape.Nodes = %+v, want 2 entries", shape.Nodes)
	}
	if shape.Nodes[0] != (NodeShape{Variable: "v", Kind: "Microsoft.Compute/virtualMachines"}) {
		t.Errorf("shape.Nodes[0] = %+v", shape.Nodes[0])
	}
	if shape.Nodes[1] != (NodeShape{Variable: "n", Kind: "Microsoft.Network/networkInterfaces"}) {
		t.Errorf("shape.Nodes[1] = %+v", shape.Nodes[1])
	}
	if len(shape.Relationships) != 1 || shape.Relationships[0] != (RelationshipShape{FromVariable: "v", ToVariable: "n", Kind: "CONTAINS"}) {
		t.Errorf("shape.Relationships = %+v, want one {v, n, CONTAINS}", shape.Relationships)
	}
}

func TestCompile_ReturnsEmptyShapeForAggregate(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v", Aggregate: "COUNT"}}},
	}}
	resolver := &fakeResolver{types: map[string]string{"vm": "Microsoft.Compute/virtualMachines"}}
	_, shape, err := Compile(context.Background(), ast, provider.Scope{}, resolver)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(shape.Nodes) != 0 {
		t.Errorf("shape.Nodes = %+v, want empty for an aggregate query", shape.Nodes)
	}
}
```

Add the two missing imports (`"context"` and `"github.com/TrimTechBr/cyphercloud/pkg/provider"`)
to `shape_test.go`'s import block alongside `"testing"` and the `core` import already shown.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./pkg/compiler/kql/... -run 'TestCompileReturnClause_InjectsShapeColumns|TestCompileReturnClause_NoShapeColumns|TestCompile_ReturnsShape|TestCompile_ReturnsEmptyShape' -v`
Expected: FAIL (build fails — `NodeShape`/`QueryShape` undefined, `compileReturnClause` wrong arity, `Compile` wrong return count)

- [ ] **Step 3: Implement `shape.go`**

```go
package kql

// NodeShape describes one MATCH node variable's identity for graph reconstruction.
type NodeShape struct {
	Variable string // the Cypher variable name, e.g. "v"
	Kind     string // the resolved canonical type, e.g. "Microsoft.Compute/virtualMachines" --
	                 // empty for a kindless node
}

// RelationshipShape describes one MATCH relationship for graph reconstruction.
type RelationshipShape struct {
	FromVariable string
	ToVariable   string
	Kind         string // the relationship label as written, e.g. "CONTAINS" -- cosmetic only,
	                     // never consulted for join lookup (matching the existing
	                     // label-independent relationship-table design)
}

// QueryShape describes a compiled query's MATCH pattern well enough for a caller to reconstruct
// a Nodes/Edges graph from the compiled query's flat result rows, using the hidden
// __shape_<var>_id/__shape_<var>_name columns Compile injects for every node variable (see
// compileReturnClause). Empty for aggregate (COUNT/SUM) queries, which collapse to one summary
// row with no per-row node identity.
type QueryShape struct {
	Nodes         []NodeShape
	Relationships []RelationshipShape
}
```

- [ ] **Step 4: Modify `return.go`'s `compileReturnClause` to accept `nodes []NodeShape` and inject shape columns**

Change the function signature and the non-aggregate branch. Find:

```go
func compileReturnClause(rc *core.ReturnClause) (returnCompilation, error) {
	var stages []string

	// outputAlias maps every name a caller could plausibly write in ORDER BY (a
	// plain item's original JsonPath, or any item's final output alias) to that
	// item's actual output column name. This is needed because the projection/
	// summarize stage below renames columns, and by the time ORDER BY runs later
	// in the pipeline, only the renamed column exists -- referencing the original
	// JsonPath (as OrderByItem.Field always holds, per the parser) would fail.
	outputAlias := make(map[string]string)
```

Replace with:

```go
func compileReturnClause(rc *core.ReturnClause, nodes []NodeShape) (returnCompilation, error) {
	var stages []string

	// outputAlias maps every name a caller could plausibly write in ORDER BY (a
	// plain item's original JsonPath, or any item's final output alias) to that
	// item's actual output column name. This is needed because the projection/
	// summarize stage below renames columns, and by the time ORDER BY runs later
	// in the pipeline, only the renamed column exists -- referencing the original
	// JsonPath (as OrderByItem.Field always holds, per the parser) would fail.
	outputAlias := make(map[string]string)
```

Then find the non-aggregate `else` branch:

```go
	} else {
		var parts []string
		for _, item := range rc.Items {
			alias := item.Alias
			if alias == "" {
				alias = returnAliasSanitizer.Replace(item.JsonPath)
			}
			outputAlias[item.JsonPath] = alias
			outputAlias[alias] = alias
			parts = append(parts, fmt.Sprintf("%s = %s", alias, item.JsonPath))
		}
		stages = append(stages, "project "+strings.Join(parts, ", "))
	}
```

Replace with (adds the shape-column injection loop after the user's own items, still inside the
same `project` stage's `parts` list):

```go
	} else {
		var parts []string
		for _, item := range rc.Items {
			alias := item.Alias
			if alias == "" {
				alias = returnAliasSanitizer.Replace(item.JsonPath)
			}
			outputAlias[item.JsonPath] = alias
			outputAlias[alias] = alias
			parts = append(parts, fmt.Sprintf("%s = %s", alias, item.JsonPath))
		}
		// Hidden shape columns: never part of what the user asked for, stripped by
		// the caller (pkg/executor) before building user-facing output. Must land
		// in this SAME project stage -- a later, separate project stage could no
		// longer see <var>, since the first project already dropped it.
		for _, n := range nodes {
			parts = append(parts,
				fmt.Sprintf("__shape_%s_id = %s.id", n.Variable, n.Variable),
				fmt.Sprintf("__shape_%s_name = %s.name", n.Variable, n.Variable),
			)
		}
		stages = append(stages, "project "+strings.Join(parts, ", "))
	}
```

Note: the aggregate (`if hasAggregate`) branch above is **not modified** — no shape columns for
aggregate queries, matching `QueryShape`'s doc comment.

- [ ] **Step 5: Update existing `return_test.go` call sites**

Every existing call `compileReturnClause(rc)` in `pkg/compiler/kql/return_test.go` becomes
`compileReturnClause(rc, nil)` — a nil `[]NodeShape` makes the new injection loop a no-op (ranging
over `nil` in Go does nothing), so every existing exact-string `want` value is unchanged. There
are 11 call sites (`TestCompileReturnClause_PlainProjectionDefaultAlias`,
`_PlainProjectionWithAlias`, `_MultipleItems`, `_Count`, `_CountWithAlias`, `_Sum`, `_OrderBy`,
`_OrderByExplicitAlias`, `_OrderByUnknownFieldIsError`, `_Limit`, `_SkipAndLimit`, `_SkipOnly`,
`_MixedPlainAndAggregateIsError`) — find every `compileReturnClause(rc)` in this file and add
`, nil` before the closing paren. Do not change any `want`/expected-error assertion — none of them
should need to change.

- [ ] **Step 6: Modify `compiler.go`'s `Compile` and `compileMatchClause`**

Find the full `Compile` function and replace it:

```go
func Compile(ctx context.Context, ast *core.Expression, scope provider.Scope, resolver ResourceTypeResolver) (provider.CompiledQuery, QueryShape, error) {
	var matchClause *core.MatchClause
	var returnClause *core.ReturnClause

	for _, clause := range ast.Clauses {
		switch c := clause.(type) {
		case *core.MatchClause:
			if matchClause != nil {
				return provider.CompiledQuery{}, QueryShape{}, fmt.Errorf("unsupported query shape: multiple MATCH clauses")
			}
			matchClause = c
		case *core.ReturnClause:
			if returnClause != nil {
				return provider.CompiledQuery{}, QueryShape{}, fmt.Errorf("unsupported query shape: multiple RETURN clauses")
			}
			returnClause = c
		case *core.CreateClause:
			return provider.CompiledQuery{}, QueryShape{}, fmt.Errorf("CypherCloud is read-only: CREATE is not supported")
		case *core.SetClause:
			return provider.CompiledQuery{}, QueryShape{}, fmt.Errorf("CypherCloud is read-only: SET is not supported")
		case *core.DeleteClause:
			return provider.CompiledQuery{}, QueryShape{}, fmt.Errorf("CypherCloud is read-only: DELETE is not supported")
		default:
			return provider.CompiledQuery{}, QueryShape{}, fmt.Errorf("unsupported clause type %T", clause)
		}
	}

	if matchClause == nil || returnClause == nil {
		return provider.CompiledQuery{}, QueryShape{}, fmt.Errorf("unsupported query shape: a compilable query needs exactly one MATCH and one RETURN clause")
	}

	matchStage, shape, err := compileMatchClause(ctx, matchClause, resolver)
	if err != nil {
		return provider.CompiledQuery{}, QueryShape{}, err
	}

	returnNodes := shape.Nodes
	hasAggregate := false
	for _, item := range returnClause.Items {
		if item.Aggregate != "" {
			hasAggregate = true
			break
		}
	}
	if hasAggregate {
		returnNodes = nil
		shape = QueryShape{}
	}

	returnResult, err := compileReturnClause(returnClause, returnNodes)
	if err != nil {
		return provider.CompiledQuery{}, QueryShape{}, err
	}

	raw := matchStage
	if returnResult.Stage != "" {
		raw = raw + " | " + returnResult.Stage
	}

	return provider.CompiledQuery{Raw: raw, Scope: scope, Skip: returnResult.Skip, Limit: returnResult.Limit}, shape, nil
}
```

Note the aggregate short-circuit: `compileMatchClause` always returns a populated `shape.Nodes`
(it doesn't know yet whether the RETURN is an aggregate), so `Compile` clears both `returnNodes`
(passed to `compileReturnClause`, so no shape columns get injected) and `shape` itself (returned
to the caller, so an aggregate query's `QueryShape` is genuinely empty, matching the design).

Find `compileMatchClause` and replace it in full:

```go
func compileMatchClause(ctx context.Context, mc *core.MatchClause, resolver ResourceTypeResolver) (string, QueryShape, error) {
	var baseStage string
	var shape QueryShape

	switch {
	case len(mc.Nodes) == 1 && len(mc.Relationships) == 0:
		node := mc.Nodes[0]
		stage, err := compileNodeStage(ctx, node.ResourceProperties.Name, node.ResourceProperties.Kind, resolver)
		if err != nil {
			return "", QueryShape{}, err
		}
		baseStage = stage

		kind := ""
		if node.ResourceProperties.Kind != "" {
			canonical, err := resolver.ResolveResourceType(ctx, node.ResourceProperties.Kind)
			if err != nil {
				return "", QueryShape{}, err
			}
			kind = canonical
		}
		shape.Nodes = []NodeShape{{Variable: node.ResourceProperties.Name, Kind: kind}}

	case len(mc.Nodes) == 2 && len(mc.Relationships) == 1:
		rel := mc.Relationships[0]
		left := rel.LeftNode.ResourceProperties
		right := rel.RightNode.ResourceProperties
		stage, err := compileRelationship(ctx, left.Name, left.Kind, right.Name, right.Kind, resolver)
		if err != nil {
			return "", QueryShape{}, err
		}
		baseStage = stage

		// compileRelationship above already succeeded, which means both kinds
		// resolved successfully -- safe to resolve them again here for the shape
		// (a cheap, pure lookup, not a network call).
		leftType, err := resolver.ResolveResourceType(ctx, left.Kind)
		if err != nil {
			return "", QueryShape{}, err
		}
		rightType, err := resolver.ResolveResourceType(ctx, right.Kind)
		if err != nil {
			return "", QueryShape{}, err
		}
		shape.Nodes = []NodeShape{
			{Variable: left.Name, Kind: leftType},
			{Variable: right.Name, Kind: rightType},
		}
		shape.Relationships = []RelationshipShape{
			{FromVariable: left.Name, ToVariable: right.Name, Kind: rel.ResourceProperties.Kind},
		}

	default:
		return "", QueryShape{}, fmt.Errorf("unsupported query shape: MATCH must have exactly one node with no relationships, or exactly two nodes joined by exactly one relationship (got %d nodes, %d relationships)", len(mc.Nodes), len(mc.Relationships))
	}

	var filterStages []string
	for _, node := range mc.Nodes {
		if node.ResourceProperties.Properties == nil {
			continue
		}
		for _, prop := range node.ResourceProperties.Properties.PropertyList {
			predicate, err := compileInlineProperty(node.ResourceProperties.Name, prop)
			if err != nil {
				return "", QueryShape{}, err
			}
			filterStages = append(filterStages, "where "+predicate)
		}
	}

	for _, filter := range mc.ExtraFilters {
		switch filter.Type {
		case "KeyValuePair":
			predicate, err := compileKeyValuePair(filter.KeyValuePair)
			if err != nil {
				return "", QueryShape{}, err
			}
			filterStages = append(filterStages, "where "+predicate)
		case "SubMatch":
			return "", QueryShape{}, fmt.Errorf("nested relationship patterns in WHERE (SubMatch) are not yet supported")
		default:
			return "", QueryShape{}, fmt.Errorf("unknown filter type %q", filter.Type)
		}
	}

	stages := append([]string{baseStage}, filterStages...)
	return strings.Join(stages, " | "), shape, nil
}
```

- [ ] **Step 7: Update existing `compiler_test.go` call sites**

Every existing `got, err := Compile(...)` in `pkg/compiler/kql/compiler_test.go` becomes
`got, _, err := Compile(...)` (discarding the new `QueryShape` return value). There are 12 call
sites across `TestCompile_SingleNodeWithWhereAndReturn`, `_KindlessNode`, `_RelationshipPattern`,
`_InlineNodeProperty`, `_RejectsCreateClause`, `_RejectsSetClause`, `_RejectsDeleteClause`,
`_RejectsMissingReturnClause`, `_RejectsTooManyNodesWithNoRelationship`, `_RejectsSubMatchFilter`,
`_UnknownRelationshipPairPropagatesError`, `_SkipProducesNoKQLTextButSetsCompiledQueryFields` —
find every `:= Compile(` in this file and add an extra `_,` before `err` on the left-hand side.

**Correction found by Task 2's implementer, caught and fixed before this plan was fully executed:**
unlike `return_test.go` (where every call site passes `nil` for `nodes`, making the injection a
true no-op), 5 of these 12 tests exercise `Compile()` end-to-end with a real, non-aggregate MATCH
clause — meaning `compileMatchClause` populates real `shape.Nodes`, which `Compile` passes straight
through to `compileReturnClause`, which **does** inject `__shape_*` columns into `Raw`. Their
pre-existing `want` strings predate this task and must gain the trailing suffix. Update exactly
these 5 (leave the other 7 — all error-path tests with no `Raw` assertion — untouched):

- `TestCompile_SingleNodeWithWhereAndReturn`: append `, __shape_v_id = v.id, __shape_v_name = v.name` to the end of `want`.
- `TestCompile_KindlessNode`: append `, __shape_x_id = x.id, __shape_x_name = x.name` to the end of `want`.
- `TestCompile_RelationshipPattern`: append `, __shape_v_id = v.id, __shape_v_name = v.name, __shape_n_id = n.id, __shape_n_name = n.name` to the end of `want`.
- `TestCompile_InlineNodeProperty`: append `, __shape_v_id = v.id, __shape_v_name = v.name` to the end of `want`.
- `TestCompile_SkipProducesNoKQLTextButSetsCompiledQueryFields`: append `, __shape_v_id = v.id, __shape_v_name = v.name` to the end of `want` — the shape columns are part of the same `project` stage as the return items regardless of `Skip`/`Limit` (those only affect whether a trailing `take` stage gets appended, handled later in the function), so this test's assertion that no `take`/`serialize`/`row_number` text appears still holds, but its `Raw` string does gain the shape suffix like the other four.

Do not change anything else about these 5 tests (their AST fixtures, `Skip`/`Limit` assertions,
etc. stay as they are) — only the `want` string's trailing text.

- [ ] **Step 8: Run tests to verify they pass**

Run: `go test ./pkg/compiler/kql/... -v`
Expected: PASS (every test in the package, old and new — 54+ from before this task plus the ~11
new ones)

- [ ] **Step 9: Commit**

```bash
git add pkg/compiler/kql/shape.go pkg/compiler/kql/shape_test.go pkg/compiler/kql/return.go pkg/compiler/kql/return_test.go pkg/compiler/kql/compiler.go pkg/compiler/kql/compiler_test.go
git commit -m "feat(kql): add QueryShape for graph reconstruction"
```

---

## Task 3: `pkg/executor` — the orchestrator

**Files:**
- Create: `pkg/executor/executor.go`
- Create: `pkg/executor/result.go`
- Create: `pkg/executor/fakes_test.go`
- Create: `pkg/executor/executor_test.go`
- Create: `pkg/executor/result_test.go`

**Interfaces:**
- Consumes: `core.Expression`, `core.QueryResult`, `core.Graph`, `core.Node`, `core.Edge` (`pkg/core`,
  unmodified); `provider.Provider`, `provider.NativeGraphQuerier`, `provider.Scope`,
  `provider.CompiledQuery`, `provider.QueryResult`, `provider.ScopeInfo` (`pkg/provider`,
  unmodified); `kql.Compile`, `kql.QueryShape`, `kql.NodeShape`, `kql.RelationshipShape`
  (`pkg/compiler/kql`, from Task 2); `config.ProfileConfig`, `config.ResolveScope`
  (`pkg/config`, unmodified).
- Produces: `type Executor struct{...}`, `func New(p provider.Provider, profileConfig
  config.ProfileConfig) *Executor`, `func (e *Executor) Execute(ctx context.Context, ast
  *core.Expression) (core.QueryResult, error)`.

- [ ] **Step 1: Write the failing tests**

Create `pkg/executor/fakes_test.go`:

```go
package executor

import (
	"context"

	"github.com/TrimTechBr/cyphercloud/pkg/provider"
)

// fakeProvider implements both provider.Provider and provider.NativeGraphQuerier.
type fakeProvider struct {
	scopes       []provider.ScopeInfo
	scopesErr    error
	queryResult  provider.QueryResult
	queryErr     error
	lastQuery    provider.CompiledQuery
	resolveTypes map[string]string
}

func (f *fakeProvider) ResolveResourceType(ctx context.Context, kind string) (string, error) {
	if t, ok := f.resolveTypes[kind]; ok {
		return t, nil
	}
	return kind, nil
}

func (f *fakeProvider) ListResources(ctx context.Context, resourceType string, scope provider.Scope) ([]provider.ResourceRef, error) {
	return nil, nil
}

func (f *fakeProvider) ListScopes(ctx context.Context) ([]provider.ScopeInfo, error) {
	return f.scopes, f.scopesErr
}

func (f *fakeProvider) NativeQuery(ctx context.Context, query provider.CompiledQuery) (provider.QueryResult, error) {
	f.lastQuery = query
	return f.queryResult, f.queryErr
}

// nonQuerierProvider implements provider.Provider but not provider.NativeGraphQuerier.
type nonQuerierProvider struct{}

func (nonQuerierProvider) ResolveResourceType(ctx context.Context, kind string) (string, error) {
	return kind, nil
}
func (nonQuerierProvider) ListResources(ctx context.Context, resourceType string, scope provider.Scope) ([]provider.ResourceRef, error) {
	return nil, nil
}
func (nonQuerierProvider) ListScopes(ctx context.Context) ([]provider.ScopeInfo, error) {
	return nil, nil
}
```

Create `pkg/executor/executor_test.go`:

```go
package executor

import (
	"context"
	"errors"
	"testing"

	"github.com/TrimTechBr/cyphercloud/pkg/config"
	"github.com/TrimTechBr/cyphercloud/pkg/core"
	"github.com/TrimTechBr/cyphercloud/pkg/provider"
)

func TestExecute_HappyPath(t *testing.T) {
	fp := &fakeProvider{
		scopes:       []provider.ScopeInfo{{ID: "sub-1", DisplayName: "Prod"}},
		resolveTypes: map[string]string{"vm": "Microsoft.Compute/virtualMachines"},
		queryResult: provider.QueryResult{Rows: []map[string]any{
			{"v_name": "web-01", "__shape_v_id": "/subscriptions/sub-1/vm1", "__shape_v_name": "web-01"},
		}},
	}
	e := New(fp, config.ProfileConfig{})

	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}},
	}}

	result, err := e.Execute(context.Background(), ast)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fp.lastQuery.Scope.Contexts == nil || fp.lastQuery.Scope.Contexts[0] != "sub-1" {
		t.Errorf("expected scope to include sub-1, got %+v", fp.lastQuery.Scope)
	}
	if len(result.Graph.Nodes) != 1 || result.Graph.Nodes[0].Id != "/subscriptions/sub-1/vm1" {
		t.Errorf("Graph.Nodes = %+v, want one node with the shape id", result.Graph.Nodes)
	}
	if _, ok := result.Data["row_0"].(map[string]any)["__shape_v_id"]; ok {
		t.Error("shape column leaked into Data — must be stripped")
	}
}

func TestExecute_ProviderNotNativeQuerier(t *testing.T) {
	e := New(nonQuerierProvider{}, config.ProfileConfig{})
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}},
	}}
	_, err := e.Execute(context.Background(), ast)
	if err == nil {
		t.Fatal("expected error for a provider that doesn't implement NativeGraphQuerier")
	}
}

func TestExecute_ListScopesError(t *testing.T) {
	fp := &fakeProvider{scopesErr: errors.New("boom")}
	e := New(fp, config.ProfileConfig{})
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}},
	}}
	_, err := e.Execute(context.Background(), ast)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_ScopeResolutionError(t *testing.T) {
	// No scopes discovered at all -> config.ResolveScope errors.
	fp := &fakeProvider{scopes: nil, resolveTypes: map[string]string{"vm": "Microsoft.Compute/virtualMachines"}}
	e := New(fp, config.ProfileConfig{})
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}},
	}}
	_, err := e.Execute(context.Background(), ast)
	if err == nil {
		t.Fatal("expected error for zero discovered scopes, got nil")
	}
}

func TestExecute_CompileError(t *testing.T) {
	// CREATE is always a compile error.
	fp := &fakeProvider{scopes: []provider.ScopeInfo{{ID: "sub-1"}}}
	e := New(fp, config.ProfileConfig{})
	ast := &core.Expression{Clauses: []core.Clause{&core.CreateClause{}}}
	_, err := e.Execute(context.Background(), ast)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_NativeQueryError(t *testing.T) {
	fp := &fakeProvider{
		scopes:       []provider.ScopeInfo{{ID: "sub-1"}},
		resolveTypes: map[string]string{"vm": "Microsoft.Compute/virtualMachines"},
		queryErr:     errors.New("boom"),
	}
	e := New(fp, config.ProfileConfig{})
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}},
	}}
	_, err := e.Execute(context.Background(), ast)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_UsesQueryContextsForScope(t *testing.T) {
	fp := &fakeProvider{
		scopes:       []provider.ScopeInfo{{ID: "sub-1", DisplayName: "Prod"}, {ID: "sub-2", DisplayName: "Staging"}},
		resolveTypes: map[string]string{"vm": "Microsoft.Compute/virtualMachines"},
		queryResult:  provider.QueryResult{Rows: []map[string]any{}},
	}
	e := New(fp, config.ProfileConfig{})
	ast := &core.Expression{
		Contexts: []string{"Staging"},
		Clauses: []core.Clause{
			&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
			&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}},
		},
	}
	_, err := e.Execute(context.Background(), ast)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fp.lastQuery.Scope.Contexts) != 1 || fp.lastQuery.Scope.Contexts[0] != "sub-2" {
		t.Errorf("expected scope narrowed to sub-2 (Staging), got %+v", fp.lastQuery.Scope)
	}
}
```

Create `pkg/executor/result_test.go`:

```go
package executor

import (
	"testing"

	"github.com/TrimTechBr/cyphercloud/pkg/compiler/kql"
	"github.com/TrimTechBr/cyphercloud/pkg/provider"
)

func TestBuildQueryResult_SingleNodeNoEdges(t *testing.T) {
	shape := kql.QueryShape{Nodes: []kql.NodeShape{{Variable: "v", Kind: "Microsoft.Compute/virtualMachines"}}}
	rows := provider.QueryResult{Rows: []map[string]any{
		{"v_name": "web-01", "__shape_v_id": "id-1", "__shape_v_name": "web-01"},
		{"v_name": "web-02", "__shape_v_id": "id-2", "__shape_v_name": "web-02"},
	}}
	got := buildQueryResult(rows, shape)
	if len(got.Graph.Nodes) != 2 {
		t.Fatalf("Graph.Nodes = %+v, want 2", got.Graph.Nodes)
	}
	if len(got.Graph.Edges) != 0 {
		t.Errorf("Graph.Edges = %+v, want 0", got.Graph.Edges)
	}
	row0 := got.Data["row_0"].(map[string]any)
	if _, ok := row0["__shape_v_id"]; ok {
		t.Error("shape column leaked into Data")
	}
	if row0["v_name"] != "web-01" {
		t.Errorf("Data row 0 v_name = %v, want web-01", row0["v_name"])
	}
}

func TestBuildQueryResult_RelationshipDedupesNodesByID(t *testing.T) {
	shape := kql.QueryShape{
		Nodes: []kql.NodeShape{
			{Variable: "v", Kind: "Microsoft.Compute/virtualMachines"},
			{Variable: "n", Kind: "Microsoft.Network/networkInterfaces"},
		},
		Relationships: []kql.RelationshipShape{{FromVariable: "v", ToVariable: "n", Kind: "CONTAINS"}},
	}
	rows := provider.QueryResult{Rows: []map[string]any{
		{"__shape_v_id": "vm-1", "__shape_v_name": "web-01", "__shape_n_id": "nic-1", "__shape_n_name": "nic-a"},
		{"__shape_v_id": "vm-1", "__shape_v_name": "web-01", "__shape_n_id": "nic-2", "__shape_n_name": "nic-b"},
	}}
	got := buildQueryResult(rows, shape)
	if len(got.Graph.Nodes) != 3 {
		t.Fatalf("Graph.Nodes = %+v, want 3 (1 vm deduped + 2 distinct nics)", got.Graph.Nodes)
	}
	if len(got.Graph.Edges) != 2 {
		t.Fatalf("Graph.Edges = %+v, want 2 (one per row)", got.Graph.Edges)
	}
	for _, e := range got.Graph.Edges {
		if e.From != "vm-1" || e.Type != "CONTAINS" {
			t.Errorf("edge = %+v, want From=vm-1 Type=CONTAINS", e)
		}
	}
}

func TestBuildQueryResult_EmptyShapeProducesEmptyGraph(t *testing.T) {
	rows := provider.QueryResult{Rows: []map[string]any{{"count": 42}}}
	got := buildQueryResult(rows, kql.QueryShape{})
	if len(got.Graph.Nodes) != 0 || len(got.Graph.Edges) != 0 {
		t.Errorf("Graph = %+v, want empty for a shapeless (aggregate) result", got.Graph)
	}
	if got.Data["row_0"].(map[string]any)["count"] != 42 {
		t.Errorf("Data not preserved correctly: %+v", got.Data)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./pkg/executor/... -v`
Expected: FAIL (build fails — package doesn't exist yet)

- [ ] **Step 3: Implement `result.go`**

```go
package executor

import (
	"fmt"
	"strings"

	"github.com/TrimTechBr/cyphercloud/pkg/compiler/kql"
	"github.com/TrimTechBr/cyphercloud/pkg/core"
	"github.com/TrimTechBr/cyphercloud/pkg/provider"
)

// buildQueryResult converts a provider.QueryResult's flat rows into a core.QueryResult, using
// shape to strip the hidden __shape_ columns out of Data and reconstruct Graph from them. Nodes
// are deduplicated by ID across rows (the same node can repeat once per row it appears in, e.g.
// a VM with multiple NICs); edges are not deduplicated -- each row's join contributes one edge,
// reflecting the query's own row multiplicity.
func buildQueryResult(result provider.QueryResult, shape kql.QueryShape) core.QueryResult {
	data := make(map[string]interface{}, len(result.Rows))
	nodesByID := make(map[string]core.Node)
	var edges []core.Edge

	for i, row := range result.Rows {
		clean := make(map[string]any, len(row))
		for k, v := range row {
			if strings.HasPrefix(k, "__shape_") {
				continue
			}
			clean[k] = v
		}
		data[fmt.Sprintf("row_%d", i)] = clean

		for _, n := range shape.Nodes {
			id, _ := row[fmt.Sprintf("__shape_%s_id", n.Variable)].(string)
			if id == "" {
				continue
			}
			name, _ := row[fmt.Sprintf("__shape_%s_name", n.Variable)].(string)
			nodesByID[id] = core.Node{Id: id, Kind: n.Kind, Name: name}
		}
		for _, r := range shape.Relationships {
			fromID, _ := row[fmt.Sprintf("__shape_%s_id", r.FromVariable)].(string)
			toID, _ := row[fmt.Sprintf("__shape_%s_id", r.ToVariable)].(string)
			if fromID == "" || toID == "" {
				continue
			}
			edges = append(edges, core.Edge{From: fromID, To: toID, Type: r.Kind})
		}
	}

	nodes := make([]core.Node, 0, len(nodesByID))
	for _, n := range nodesByID {
		nodes = append(nodes, n)
	}
	return core.QueryResult{Data: data, Graph: core.Graph{Nodes: nodes, Edges: edges}}
}
```

- [ ] **Step 4: Implement `executor.go`**

```go
package executor

import (
	"context"
	"fmt"

	"github.com/TrimTechBr/cyphercloud/pkg/compiler/kql"
	"github.com/TrimTechBr/cyphercloud/pkg/config"
	"github.com/TrimTechBr/cyphercloud/pkg/core"
	"github.com/TrimTechBr/cyphercloud/pkg/provider"
)

// Executor orchestrates one CLI/session's queries: resolve scope, compile, execute, shape
// results. Constructed once per CLI invocation or shell session -- never a process-wide
// singleton.
type Executor struct {
	provider      provider.Provider
	profileConfig config.ProfileConfig
}

func New(p provider.Provider, profileConfig config.ProfileConfig) *Executor {
	return &Executor{provider: p, profileConfig: profileConfig}
}

// Execute parses nothing itself -- ast is already parsed (via core.ParseQuery) by the caller.
func (e *Executor) Execute(ctx context.Context, ast *core.Expression) (core.QueryResult, error) {
	querier, ok := e.provider.(provider.NativeGraphQuerier)
	if !ok {
		return core.QueryResult{}, fmt.Errorf("provider does not support query execution")
	}

	discovered, err := e.provider.ListScopes(ctx)
	if err != nil {
		return core.QueryResult{}, fmt.Errorf("listing accessible scopes: %w", err)
	}
	scope, err := config.ResolveScope(discovered, e.profileConfig, ast.Contexts)
	if err != nil {
		return core.QueryResult{}, fmt.Errorf("resolving scope: %w", err)
	}

	compiled, shape, err := kql.Compile(ctx, ast, scope, e.provider)
	if err != nil {
		return core.QueryResult{}, fmt.Errorf("compiling query: %w", err)
	}

	result, err := querier.NativeQuery(ctx, compiled)
	if err != nil {
		return core.QueryResult{}, fmt.Errorf("executing query: %w", err)
	}

	return buildQueryResult(result, shape), nil
}
```

- [ ] **Step 5: Run tests to verify they pass**

Run: `go test ./pkg/executor/... -v`
Expected: PASS (every test in this new package)

- [ ] **Step 6: Commit**

```bash
git add pkg/executor/executor.go pkg/executor/result.go pkg/executor/fakes_test.go pkg/executor/executor_test.go pkg/executor/result_test.go
git commit -m "feat(executor): add the query orchestrator"
```

---

## Task 4: `cmd/cyphercloud` — `--cloud`/`--profile` flags and `newExecutor`

**Files:**
- Modify: `cmd/cyphercloud/root.go`
- Modify: `cmd/cyphercloud/api.go`
- Modify: `cmd/cyphercloud/root_test.go` (if it references removed flags/vars — check and adjust)

**Interfaces:**
- Consumes: `config.Resolve`, `config.ResolveProfileConfig`, `config.GlobalConfigPath` (Task 1,
  `pkg/config`, unmodified aside from Task 1's additions), `azure.New` (`pkg/provider/azure`,
  unmodified), `executor.New` (Task 3).
- Produces: `func newExecutor(cmd *cobra.Command) (*executor.Executor, error)` (replaces
  `newProvider`), persistent `--cloud`/`--profile` flags on `rootCmd`.

- [ ] **Step 1: Modify `root.go`**

Remove these three lines from `init()`:

```go
	rootCmd.PersistentFlags().StringVarP(&core.Namespace, "namespace", "n", "default", "The namespace to query against")
	rootCmd.PersistentFlags().BoolVarP(&core.AllNamespaces, "all-namespaces", "A", false, "Query all namespaces")
	rootCmd.PersistentFlags().StringVar(&core.KubeContext, "context", "", "The kubeconfig context to use (defaults to the current context)")
```

Add these two flags in their place (same `init()` function):

```go
	rootCmd.PersistentFlags().String("cloud", "", "The cloud to query (e.g. azure) — overrides config file and CYPHERCLOUD_CLOUD")
	rootCmd.PersistentFlags().String("profile", "", "The profile to use — overrides config file and CYPHERCLOUD_PROFILE")
```

Update the stale `Short`/`Long` text on `rootCmd`:

```go
	Short: "CypherCloud is a tool for querying cloud resources",
	Long:  `CypherCloud allows you to query cloud resources using a Cypher-like query language.`,
```

Remove the now-unused `"github.com/TrimTechBr/cyphercloud/pkg/core"` import from `root.go` if
nothing else in the file still references `core.` (check: `core.LogLevel` is still set in
`validateGlobalFlags` — the import stays; only remove it if that line goes too, which it doesn't
in this task).

- [ ] **Step 2: Modify `api.go`: replace `newProvider` with `newExecutor`**

Replace:

```go
// newProvider returns an error until a real cloud provider is wired up — that
// lands in a later sub-project.
func newProvider() (provider.Provider, error) {
	return nil, fmt.Errorf("no provider configured yet — cloud provider support lands in a later sub-project")
}
```

with:

```go
// newExecutor resolves the --cloud/--profile selection (flags on cmd, env vars, then config
// files), constructs the corresponding provider, and wraps both in an *executor.Executor.
func newExecutor(cmd *cobra.Command) (*executor.Executor, error) {
	cloudFlag, _ := cmd.Flags().GetString("cloud")
	profileFlag, _ := cmd.Flags().GetString("profile")

	localPath := ".cyphercloud/config"
	globalPath, err := config.GlobalConfigPath()
	if err != nil {
		return nil, fmt.Errorf("resolving global config path: %w", err)
	}

	sel, err := config.Resolve(config.ResolveOptions{
		CloudFlag: cloudFlag, ProfileFlag: profileFlag,
		LocalPath: localPath, GlobalPath: globalPath,
	})
	if err != nil {
		return nil, err
	}
	profileConfig, err := config.ResolveProfileConfig(sel, localPath, globalPath)
	if err != nil {
		return nil, err
	}

	var p provider.Provider
	switch sel.Cloud {
	case "azure":
		p, err = azure.New()
	default:
		return nil, fmt.Errorf("unsupported cloud %q — only \"azure\" is supported today", sel.Cloud)
	}
	if err != nil {
		return nil, fmt.Errorf("constructing %s provider: %w", sel.Cloud, err)
	}

	return executor.New(p, profileConfig), nil
}
```

Update `api.go`'s import block: add `"github.com/spf13/cobra"`,
`"github.com/TrimTechBr/cyphercloud/pkg/config"`,
`"github.com/TrimTechBr/cyphercloud/pkg/executor"`,
`"github.com/TrimTechBr/cyphercloud/pkg/provider/azure"`; the existing `"github.com/TrimTechBr/
cyphercloud/pkg/core"` and `"github.com/TrimTechBr/cyphercloud/pkg/provider"` imports stay (still
used by `handleQuery`, updated in Task 7).

- [ ] **Step 3: Check `root_test.go` for references to removed flags**

Read `cmd/cyphercloud/root_test.go`. If any test asserts on `--namespace`, `-A`,
`--all-namespaces`, `--context`, `core.Namespace`, `core.AllNamespaces`, or `core.KubeContext`,
remove or adapt that specific assertion (don't restructure the rest of the file). If none exist,
no change needed here.

- [ ] **Step 4: Delete the dead `QueryExecutor` machinery from `pkg/core/engine.go`**

This is the other half of replacing `pkg/core.QueryExecutor` with `pkg/executor` (Task 3 created
the replacement; this step removes the original). Every remaining reference to
`core.GetQueryExecutorInstance`/`core.QueryExecutor`/`core.Namespace`/`core.KubeContext`/
`core.AllNamespaces` in `cmd/cyphercloud` is removed by Tasks 5-7 (not yet, as of this step) — safe
to delete now regardless, since Go does not error on an unused *exported* symbol, only on an
unused import or local variable, and this task already leaves `go build ./...` red until Task 7
for unrelated reasons (the `newProvider` → `newExecutor` rename).

**Also delete `pkg/core/graph.go` in this step** — its only content is
`func (q *QueryExecutor) buildGraph(...)`, a method whose receiver type no longer exists once the
above trim lands, with zero other callers anywhere in the repo (confirmed already dead in an
earlier sub-project's audit). Unlike the unused-exported-symbol case above, this one is not
optional: a method on a deleted type is a real compile error in `pkg/core` itself, not merely dead
weight `cmd/cyphercloud`'s not-yet-migrated callers leave hanging — `pkg/core` must vet clean at
the end of this task, and `graph.go` blocks that unless it's removed too.

Replace `pkg/core/engine.go` in full:

```go
// pkg/core/engine.go
package core

type Node struct {
	Id        string
	Kind      string
	Name      string
	Namespace string
}

type Edge struct {
	From string
	To   string
	Type string
}

type Graph struct {
	Nodes []Node
	Edges []Edge
}

type QueryResult struct {
	Data  map[string]interface{}
	Graph Graph
}

var (
	LogLevel     string
	OutputFormat string
	CleanOutput  bool
	NoColor      bool
)
```

This drops the `fmt`, `sync`, and `github.com/TrimTechBr/cyphercloud/pkg/provider` imports
entirely — nothing in the trimmed file uses any of them. `Node`, `Edge`, `Graph`, `QueryResult`
are unchanged (including `Node.Namespace`, left in place even though nothing sets it for Azure
resources — not worth a struct change for an unused, harmlessly-empty field). `LogLevel`,
`OutputFormat`, `CleanOutput`, `NoColor` are unchanged — they're generic CLI state, not
Kubernetes-specific, and stay referenced by `cmd/cyphercloud` exactly as before.

- [ ] **Step 5: Check for any other `pkg/core` test files referencing the deleted symbols**

Search `pkg/core/*_test.go` for `QueryExecutor`, `NewQueryExecutor`, `GetQueryExecutorInstance`,
`.Provider()` (the deleted method), `core.Namespace`, `core.KubeContext`, `core.AllNamespaces`.
Delete any test function that exists solely to exercise one of these deleted symbols. Do not
delete a test that happens to share a file with one of these but tests something else (e.g. a
`Node`/`Graph`/`QueryResult` struct-shape test, if any exist) — trim only what's actually gone.

- [ ] **Step 6: Verify it builds** (this task alone leaves `handleQuery`, `query.go`, `shell.go`,
`web.go` calling the now-deleted `newProvider` — that's expected and fixed by Tasks 5-7; for
*this* task, confirm only that `api.go`'s `newExecutor` function and the trimmed `engine.go`
themselves compile in isolation by checking for syntax/import errors, not a full `go build`)

Run: `export PATH="/c/Program Files/Go/bin:$PATH" && go vet ./cmd/cyphercloud/... ./pkg/core/... 2>&1 | head -50`
Expected: `pkg/core` vets clean (nothing there references the deleted symbols anymore, per Steps
4-5). `cmd/cyphercloud` reports undefined `newProvider` at other call sites (query.go, shell.go,
web.go, `handleQuery`) — this is expected at this point in the plan; those are fixed in Tasks 5-7.
Confirm the `cmd/cyphercloud` errors are ONLY about `newProvider` being undefined (i.e.,
`newExecutor` itself has no syntax errors) before moving on.

- [ ] **Step 7: Commit**

```bash
git add cmd/cyphercloud/root.go cmd/cyphercloud/api.go pkg/core/engine.go
git commit -m "feat(cli): add --cloud/--profile flags and newExecutor; delete pkg/core.QueryExecutor"
```

(The repo will not build cleanly again until Task 7 lands — that's expected for this multi-task
sequence; each task's own diff is complete and reviewable on its own even though `go build ./...`
only goes green again at the end. Say so explicitly in this task's report.)

---

## Task 5: `cmd/cyphercloud/query.go` — use `newExecutor`

**Files:**
- Modify: `cmd/cyphercloud/query.go`

**Interfaces:**
- Consumes: `newExecutor` (Task 4), `executor.Executor.Execute` (Task 3).
- Produces: updated `queryCmd.Run` and `runQuery`, with the test-injection seam
  `newExecutorFunc` replacing `newQueryExecutor`/`executeMethod`.

- [ ] **Step 1: Replace the whole file**

```go
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/TrimTechBr/cyphercloud/pkg/core"
	"github.com/spf13/cobra"
	"golang.org/x/term"
	"gopkg.in/yaml.v3"
)

var (
	parseQuery      = core.ParseQuery
	newExecutorFunc = newExecutor
)

var queryCmd = &cobra.Command{
	Use:   "query [Cypher-inspired query]",
	Short: "Execute a Cypher-inspired query against Azure",
	Long:  `Use the 'query' subcommand to execute a single Cypher-inspired query against your Azure resources.`,
	Args:  cobra.ExactArgs(1),
	PreRunE: func(cmd *cobra.Command, args []string) error {
		// Set CleanOutput to true before validating format
		core.CleanOutput = true

		// Validate format flag
		f := cmd.Flag("format").Value.String()
		if f != "yaml" && f != "json" {
			return fmt.Errorf("invalid value for --format: must be 'json' or 'yaml'")
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		exec, err := newExecutorFunc(cmd)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error creating executor: ", err)
			os.Exit(1)
		}
		runQuery(cmd, exec, args, os.Stdout)
	},
}

func runQuery(cmd *cobra.Command, exec queryExecutor, args []string, w io.Writer) {
	queryStr := args[0]

	// Check if the input query consists only of comments and whitespace
	isOnlyComments := true
	potentialLines := strings.Split(queryStr, "\n")
	for _, potentialLine := range potentialLines {
		trimmedLine := strings.TrimSpace(potentialLine)
		if trimmedLine != "" && !strings.HasPrefix(trimmedLine, "//") {
			isOnlyComments = false
			break
		}
	}

	if isOnlyComments {
		// If only comments or empty, do nothing and exit cleanly.
		return
	}

	// Parse the query to get an AST
	ast, err := parseQuery(queryStr)
	if err != nil {
		fmt.Fprintln(w, "Error parsing query: ", err)
		return
	}

	// Execute the query
	results, err := exec.Execute(cmd.Context(), ast)
	if err != nil {
		fmt.Fprintln(w, "Error executing query: ", err)
		return
	}

	// Marshal data based on the output format
	var output []byte
	if core.OutputFormat == "json" {
		output, err = json.MarshalIndent(results.Data, "", "  ")
		if err == nil && !returnRawJsonOutput && term.IsTerminal(int(os.Stdout.Fd())) {
			output = []byte(formatJson(string(output)))
		}
	} else {
		output, err = yaml.Marshal(results.Data)
	}

	// Handle marshalling errors
	if err != nil {
		fmt.Fprintln(w, "Error marshalling results: ", err)
		return
	}

	if string(output) != "{}" {
		fmt.Fprintln(w, string(output))
	}
}

// queryExecutor is the minimal interface runQuery needs — satisfied by *executor.Executor.
// Declared here (rather than importing pkg/executor's concrete type directly into every call
// site) purely so tests can pass a lightweight stand-in without constructing a real provider.
type queryExecutor interface {
	Execute(ctx context.Context, ast *core.Expression) (core.QueryResult, error)
}

func init() {
	rootCmd.AddCommand(queryCmd)
	queryCmd.Flags().StringVar(&core.OutputFormat, "format", "json", "Output format (json or yaml)")
	queryCmd.PersistentFlags().BoolVarP(&returnRawJsonOutput, "raw-output", "r", false, "Disable JSON output formatting")
}
```

Note: `runQuery`'s signature changed (`args []string, w io.Writer` → `cmd *cobra.Command, exec
queryExecutor, args []string, w io.Writer`) and it no longer constructs its own executor — this is
the direct fix for the double-construction bug (`Run` now builds the executor exactly once and
passes it in). `cmd.Context()` is cobra's built-in per-invocation `context.Context` (defaults to
`context.Background()` if never explicitly set — no new wiring needed for this to work).

- [ ] **Step 2: Check `query_test.go` for now-invalid references**

Read `cmd/cyphercloud/query_test.go`. It very likely references the deleted `newQueryExecutor`/
`executeMethod` vars and calls `runQuery(args, w)` with the old 2-argument signature. Update every
such test to use `newExecutorFunc` (a `func(cmd *cobra.Command) (*executor.Executor, error)`,
override-able the same way `newQueryExecutor` was) and the new 4-argument `runQuery(cmd, exec,
args, w)` signature, constructing a `queryExecutor`-satisfying stand-in per test as needed (a
small test-local struct with an `Execute` method returning canned results/errors, following the
same shape as `pkg/executor`'s own `fakeProvider` pattern from Task 3). Do not delete test cases —
adapt each to the new signatures, preserving what behavior each one was verifying.

- [ ] **Step 3: Run tests to verify they pass**

Run: `go test ./cmd/cyphercloud/... -run TestQuery -v`
Expected: PASS (full `go build ./...` still won't be clean until Task 7 — that's expected, note it
in the report same as Task 4)

- [ ] **Step 4: Commit**

```bash
git add cmd/cyphercloud/query.go cmd/cyphercloud/query_test.go
git commit -m "feat(cli): wire query command to newExecutor"
```

---

## Task 6: `cmd/cyphercloud/shell.go` — use `newExecutor`, remove `\n`/namespace machinery

**Files:**
- Modify: `cmd/cyphercloud/shell.go`
- Modify: `cmd/cyphercloud/shell_test.go` (adjust references to removed pieces)

**Interfaces:**
- Consumes: `newExecutor` (Task 4), `executor.Executor` (Task 3).
- Produces: updated `ShellCmd.Run`, `initAndRunShell`, `executeStatement`, `shellPrompt`;
  `executor` package var becomes `*executor.Executor`; `SetQueryExecutor` becomes `SetExecutor`.

This is the largest, most delicate file in the plan — it has significant untouched machinery
(syntax highlighting, macro execution, graph/JSON rendering via `processQuery`/
`buildDataAndGraph`/`sanitizeGraph`/`drawGraph`) that this task does **not** need to modify, since
it already correctly consumes whatever shape `core.QueryResult{Data, Graph}` carries — Task 2/3
populate that shape correctly; this task only needs to fix how the executor itself is constructed
and called.

- [ ] **Step 1: Replace `ShellCmd`'s `Run` and the `PreRunE`'s context-fetching lines**

Find:

```go
var ShellCmd = &cobra.Command{
	Use:   "shell",
	Short: "Launch an interactive shell",
	Long:  `Start an interactive shell for executing Cypher-inspired queries against Kubernetes.`,
	PreRunE: func(cmd *cobra.Command, args []string) error {
		// Validate format flag
		f := cmd.Flag("format").Value.String()
		if f != "yaml" && f != "json" {
			return fmt.Errorf("invalid value for --format: must be 'json' or 'yaml'")
		}
		// Get the name of the current Kubernetes context
		contextName, namespace, err := getCurrentContext()
		if err != nil {
			return fmt.Errorf("error getting current context: %v", err)
		}
		ctx = contextName

		if namespace != "" && namespace != "default" {
			core.Namespace = namespace
		}

		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		showSplash()

		// Create provider with context config
		provider, err := newProvider()
		if err != nil {
			fmt.Printf("Error creating provider: %v\n", err)
			return
		}

		executor = core.GetQueryExecutorInstance(provider)
		if executor == nil {
			return
		}

		initAndRunShell(cmd, args)
	},
}

var executor *core.QueryExecutor
```

Replace with:

```go
var ShellCmd = &cobra.Command{
	Use:   "shell",
	Short: "Launch an interactive shell",
	Long:  `Start an interactive shell for executing Cypher-inspired queries against Azure.`,
	PreRunE: func(cmd *cobra.Command, args []string) error {
		// Validate format flag
		f := cmd.Flag("format").Value.String()
		if f != "yaml" && f != "json" {
			return fmt.Errorf("invalid value for --format: must be 'json' or 'yaml'")
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		showSplash()

		exec, err := newExecutorFunc(cmd)
		if err != nil {
			fmt.Printf("Error creating executor: %v\n", err)
			return
		}
		shellExecutor = exec

		initAndRunShell(cmd, args)
	},
}

var shellExecutor queryExecutor
```

(`queryExecutor` is the small interface defined in `query.go`, Task 5 — reused here rather than
duplicated, since both files are `package main`.)

- [ ] **Step 2: Update `SetQueryExecutor`, `shellPrompt`, `multiLinePrompt`, `getPromptColor`**

Find:

```go
func SetQueryExecutor(exec *core.QueryExecutor) {
	executor = exec
}

var getCurrentContextFunc = getCurrentContextFromConfig

func getCurrentContext() (string, string, error) {
	return getCurrentContextFunc()
}

// getCurrentContextFromConfig previously read the current context/namespace
// from kubeconfig. With the Kubernetes-specific provider removed, there is no
// kubeconfig to read; return empty values instead of erroring so the shell
// still starts and renders its prompt (context/namespace just show as empty).
func getCurrentContextFromConfig() (string, string, error) {
	return "", "", nil
}
```

Replace with:

```go
func SetExecutor(exec queryExecutor) {
	shellExecutor = exec
}
```

(`getCurrentContextFunc`/`getCurrentContext`/`getCurrentContextFromConfig` are deleted outright —
they only ever fed the now-deleted `core.Namespace`/`ctx` Kubernetes-context display, and always
returned empty values already.)

Find:

```go
func shellPrompt() string {
	ns := core.Namespace
	color := getPromptColor(ns)
	if ns == "" {
		ns = "ALL NAMESPACES"
	}

	prompt := fmt.Sprintf("(%s) %s »", ctx, ns)
	return wrapInColor(prompt, color) + " "
}

func multiLinePrompt() string {
	shellPromptLength := len(regexp.MustCompile(`\033\[[0-9;]*m`).ReplaceAllString(shellPrompt(), ""))
	prompt := fmt.Sprintf("%s»", strings.Repeat(" ", shellPromptLength-3))
	return wrapInColor(prompt, getPromptColor(core.Namespace)) + " "
}

func getPromptColor(ns string) int {
	if ns == "" {
		return 31
	}
	return 32
}
```

Replace with:

```go
func shellPrompt() string {
	prompt := "cyphercloud »"
	return wrapInColor(prompt, 32) + " "
}

func multiLinePrompt() string {
	shellPromptLength := len(regexp.MustCompile(`\033\[[0-9;]*m`).ReplaceAllString(shellPrompt(), ""))
	prompt := fmt.Sprintf("%s»", strings.Repeat(" ", shellPromptLength-3))
	return wrapInColor(prompt, 32) + " "
}
```

Remove the now-unused package-level `var ctx string` declaration (it was only ever set by the
deleted `PreRunE` context-fetching code and read by `shellPrompt`, both gone now).

- [ ] **Step 3: Update `initAndRunShell`**

Find:

```go
func initAndRunShell(_ *cobra.Command, _ []string) {
	// Create the provider
	p, err := newProvider()
	if err != nil {
		fmt.Println("Error creating provider:", err)
		os.Exit(1)
	}

	// Initialize the executor instance with the provider
	executor = core.GetQueryExecutorInstance(p)
	if executor == nil {
		fmt.Println("Error initializing query executor")
		os.Exit(1)
	}

	// Get current context
	currentContext, _, err := getCurrentContext()
	if err != nil {
		fmt.Println("Error getting current context:", err)
		os.Exit(1)
	}
	ctx = currentContext

	// Initialize shell environment
	if core.AllNamespaces {
		core.Namespace = ""
		core.AllNamespaces = false
	}

	// Load default macros
```

Replace with:

```go
func initAndRunShell(_ *cobra.Command, _ []string) {
	// shellExecutor is already set by ShellCmd.Run before this is called.

	// Load default macros
```

- [ ] **Step 4: Remove the `\n <namespace>` backslash command**

Find:

```go
		if input == "\\n" {
			fmt.Println("Namespace cannot be empty. Usage: \\n <namespace>|all")
			continue
		}

		if strings.HasPrefix(input, "\\n ") {
			input = strings.TrimPrefix(input, "\\n ")
			if strings.ToLower(input) == "all" {
				core.Namespace = ""
			} else {
				core.Namespace = strings.ToLower(input)
			}
			rl.SetPrompt(shellPrompt())
		} else if input == "\\d" {
```

Replace with (deleting the `\n`/`\n ` blocks entirely, keeping the `\d` branch as the new first
`else if` in the chain — this becomes a plain `if`):

```go
		if input == "\\d" {
```

- [ ] **Step 5: Update `executeStatement`**

Find:

```go
func executeStatement(query string) (string, error) {
	ast, err := core.ParseQuery(query)
	if err != nil {
		return "", fmt.Errorf("error parsing query >> %s", err)
	}

	results, err := executor.Execute(ast, core.Namespace)
	if err != nil {
		return "", fmt.Errorf("error executing query >> %s", err)
	}
```

Replace with:

```go
func executeStatement(query string) (string, error) {
	ast, err := core.ParseQuery(query)
	if err != nil {
		return "", fmt.Errorf("error parsing query >> %s", err)
	}

	results, err := shellExecutor.Execute(context.Background(), ast)
	if err != nil {
		return "", fmt.Errorf("error executing query >> %s", err)
	}
```

Add `"context"` to `shell.go`'s import block.

- [ ] **Step 6: Remove the `\n`/`\A` entries from `printHelp()`**

Find (inside the big `fmt.Printf` call's argument list in `printHelp`):

```go
		formatCmd("\\n, \\namespace <name>", "Switch to namespace"),
		formatCmd("\\A, \\all-namespaces", "Query all namespaces"),
```

Remove both lines (and update the format string's corresponding `%s\n` placeholders — count the
remaining `formatCmd`/`wrapInColor` arguments after removal and adjust the number of `%s` lines in
the format string at the top of `printHelp` to match exactly; mismatched counts will panic at
runtime, not just look wrong, so verify by running the shell's `help` command manually in Step 9's
manual check, not just by reading the diff).

- [ ] **Step 7: Check `shell_test.go` for now-invalid references**

Read `cmd/cyphercloud/shell_test.go`. Update any reference to `core.QueryExecutor`,
`SetQueryExecutor`, `getCurrentContext`/`getCurrentContextFunc`, `core.Namespace`,
`core.AllNamespaces`, or the `\n`/`\A` shell commands to match this task's changes — replace
`SetQueryExecutor(...)` calls with `SetExecutor(...)`, remove any test asserting `\n` namespace-
switch behavior (the feature is gone), and adapt any fixture constructing a `*core.QueryExecutor`
to instead satisfy the `queryExecutor` interface (a small test-local stand-in, same pattern as
Task 5). Do not delete unrelated test cases.

- [ ] **Step 8: Run tests to verify they pass**

Run: `go test ./cmd/cyphercloud/... -run TestShell -v`
Expected: PASS (full `go build ./...` still won't be clean until Task 7 lands — expected)

- [ ] **Step 9: Commit**

```bash
git add cmd/cyphercloud/shell.go cmd/cyphercloud/shell_test.go
git commit -m "feat(cli): wire shell command to newExecutor, remove namespace/context machinery"
```

---

## Task 7: `cmd/cyphercloud/web.go` + `api.go` — shared executor for the web API

**Files:**
- Modify: `cmd/cyphercloud/web.go`
- Modify: `cmd/cyphercloud/api.go`
- Modify: `cmd/cyphercloud/api_test.go` (if it references the old `handleQuery`/`setupAPIRoutes`
  signatures)

**Interfaces:**
- Consumes: `newExecutor` (Task 4), `queryExecutor` (Task 5).
- Produces: `setupAPIRoutes(router *gin.Engine, exec queryExecutor)`,
  `handleQuery(exec queryExecutor) gin.HandlerFunc`.

This is the third and last place the double-construction bug lived: `runWeb` already built one
provider/executor into the package `executor` var, but `handleQuery` (called per HTTP request)
built a completely separate one every time, ignoring `runWeb`'s. This task fixes it by passing the
executor into the route-registration function once, closed over by the handler.

- [ ] **Step 1: Modify `api.go`: `handleQuery` becomes a handler factory**

Find:

```go
func setupAPIRoutes(router *gin.Engine) {
	api := router.Group("/api")
	{
		api.POST("/query", handleQuery)
		api.GET("/health", handleHealth)

		api.GET("/config", handleGetConfig)
		api.POST("/config", handleSetConfig)
	}
}

func handleQuery(c *gin.Context) {
	var req QueryRequest
	if err := c.BindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Invalid request: %v", err)})
		return
	}

	// Create the provider
	p, err := newProvider()
	if err != nil {
		fmt.Printf("Provider error: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Error creating provider: %v", err)})
		return
	}

	// Initialize the executor instance with the provider
	executor := core.GetQueryExecutorInstance(p)
	if executor == nil {
		fmt.Printf("Failed to initialize executor\n")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to initialize query executor"})
		return
	}

	// Parse the query
	ast, err := core.ParseQuery(req.Query)
	if err != nil {
		fmt.Printf("Parse error: %v\n", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Error parsing query: %v", err)})
		return
	}

	// Execute the query
	result, err := executor.Execute(ast, core.Namespace)
	if err != nil {
		fmt.Printf("Execution error: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Error executing query: %v", err)})
		return
	}
```

Replace with:

```go
func setupAPIRoutes(router *gin.Engine, exec queryExecutor) {
	api := router.Group("/api")
	{
		api.POST("/query", handleQuery(exec))
		api.GET("/health", handleHealth)

		api.GET("/config", handleGetConfig)
		api.POST("/config", handleSetConfig)
	}
}

func handleQuery(exec queryExecutor) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req QueryRequest
		if err := c.BindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Invalid request: %v", err)})
			return
		}

		// Parse the query
		ast, err := core.ParseQuery(req.Query)
		if err != nil {
			fmt.Printf("Parse error: %v\n", err)
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Error parsing query: %v", err)})
			return
		}

		// Execute the query
		result, err := exec.Execute(c.Request.Context(), ast)
		if err != nil {
			fmt.Printf("Execution error: %v\n", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Error executing query: %v", err)})
			return
		}
```

The rest of the original `handleQuery` body (node dedup, JSON marshaling, graph sanitizing,
`c.JSON(http.StatusOK, ...)`) stays exactly as-is, just now inside the returned closure — indent
it one level further and close with an extra `}` for the returned `func(c *gin.Context) { ... }`.

- [ ] **Step 2: Modify `web.go`'s `runWeb`**

Find:

```go
	// Create the provider
	provider, err := newProvider()
	if err != nil {
		fmt.Printf("Error creating provider: %v\n", err)
		os.Exit(1)
	}

	// Initialize the executor instance with the provider
	executor = core.GetQueryExecutorInstance(provider)
	if executor == nil {
		fmt.Printf("Error initializing query executor\n")
		return
	}

	// Set Gin to release mode to disable logging
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()

	// Setup API routes first
	setupAPIRoutes(router)
```

Replace with:

```go
	// Create the executor
	exec, err := newExecutorFunc(cmd)
	if err != nil {
		fmt.Printf("Error creating executor: %v\n", err)
		os.Exit(1)
	}

	// Set Gin to release mode to disable logging
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()

	// Setup API routes first
	setupAPIRoutes(router, exec)
```

Remove the now-unused `"github.com/TrimTechBr/cyphercloud/pkg/core"` import from `web.go` if
nothing else in the file references `core.` (check first — `runWeb`'s signature and body don't
otherwise use it after this change).

- [ ] **Step 3: Check `api_test.go` for now-invalid references**

Read `cmd/cyphercloud/api_test.go` (or wherever `handleQuery`/`setupAPIRoutes` are tested — search
the whole `cmd/cyphercloud` directory for test files calling either). Update any call site to
match the new signatures (`setupAPIRoutes(router, exec)`, `handleQuery(exec)`), constructing a
`queryExecutor`-satisfying stand-in the same way Task 5/6's test updates do.

- [ ] **Step 4: Run the full test suite and build**

Run:
```bash
export PATH="/c/Program Files/Go/bin:$PATH"
go build ./...
go test ./cmd/cyphercloud/... -v
```
Expected: **both succeed** — this is the first point since Task 4 where `go build ./...` is clean
again across the whole repository (Tasks 4-6 each left it red on purpose, per their own notes).

- [ ] **Step 5: Commit**

```bash
git add cmd/cyphercloud/web.go cmd/cyphercloud/api.go cmd/cyphercloud/api_test.go
git commit -m "feat(cli): wire web/api commands to a shared executor, fixing double-construction"
```

---

## Task 8: `cmd/cyphercloud config` — `set-cloud`/`set-profile` subcommands

**Files:**
- Create: `cmd/cyphercloud/config.go`
- Create: `cmd/cyphercloud/config_test.go`

**Interfaces:**
- Consumes: `config.SetCurrent`, `config.SetProfile`, `config.GlobalConfigPath` (Task 1).
- Produces: `configCmd`, `configSetCloudCmd`, `configSetProfileCmd` cobra commands.

- [ ] **Step 1: Write the failing tests**

Create `cmd/cyphercloud/config_test.go`:

```go
package main

import (
	"bytes"
	"testing"
)

func TestConfigSetCloudCmd_WritesConfig(t *testing.T) {
	dir := t.TempDir()
	origGlobalConfigPathFunc := globalConfigPathFunc
	globalConfigPathFunc = func() (string, error) { return dir + "/config", nil }
	defer func() { globalConfigPathFunc = origGlobalConfigPathFunc }()

	cmd := configSetCloudCmd
	cmd.SetArgs([]string{"azure"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestConfigSetProfileCmd_ErrorsWithNoCloudYet(t *testing.T) {
	dir := t.TempDir()
	origGlobalConfigPathFunc := globalConfigPathFunc
	globalConfigPathFunc = func() (string, error) { return dir + "/config", nil }
	defer func() { globalConfigPathFunc = origGlobalConfigPathFunc }()

	cmd := configSetProfileCmd
	cmd.SetArgs([]string{"prod"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err == nil {
		t.Fatal("expected error when no cloud is configured yet, got nil")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./cmd/cyphercloud/... -run TestConfigSet -v`
Expected: FAIL (build fails — `configSetCloudCmd`, `configSetProfileCmd`, `globalConfigPathFunc`
undefined)

- [ ] **Step 3: Implement `config.go`**

```go
package main

import (
	"github.com/TrimTechBr/cyphercloud/pkg/config"
	"github.com/spf13/cobra"
)

// globalConfigPathFunc is a seam for testing — overridden in tests to point at a temp file
// instead of the real ~/.cyphercloud/config.
var globalConfigPathFunc = config.GlobalConfigPath

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage CypherCloud configuration",
}

var configSetCloudCmd = &cobra.Command{
	Use:   "set-cloud <cloud>",
	Short: "Set the default cloud (and optionally profile) in the global config file",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		// Deliberately named --default-profile, not --profile: rootCmd already
		// registers a persistent --profile flag (Task 4) meaning "which profile
		// to use for this invocation" — a local flag on this subcommand named
		// --profile would shadow it (cobra allows this) but mean something
		// different here ("which profile to pair with the cloud being set"),
		// which is confusing even though it would technically work.
		profile, _ := cmd.Flags().GetString("default-profile")
		path, err := globalConfigPathFunc()
		if err != nil {
			return err
		}
		if err := config.SetCurrent(path, args[0], profile); err != nil {
			return err
		}
		cmd.Printf("Set current cloud to %q\n", args[0])
		return nil
	},
}

var configSetProfileCmd = &cobra.Command{
	Use:   "set-profile <profile>",
	Short: "Set the default profile for the currently configured cloud",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		path, err := globalConfigPathFunc()
		if err != nil {
			return err
		}
		if err := config.SetProfile(path, args[0]); err != nil {
			return err
		}
		cmd.Printf("Set current profile to %q\n", args[0])
		return nil
	},
}

func init() {
	rootCmd.AddCommand(configCmd)
	configCmd.AddCommand(configSetCloudCmd)
	configCmd.AddCommand(configSetProfileCmd)
	configSetCloudCmd.Flags().String("default-profile", "", "Profile to pair with the cloud (defaults to the cloud's configured default, or \"default\")")
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./cmd/cyphercloud/... -v`
Expected: PASS (every test in `cmd/cyphercloud`, old and new)

- [ ] **Step 5: Commit**

```bash
git add cmd/cyphercloud/config.go cmd/cyphercloud/config_test.go
git commit -m "feat(cli): add config set-cloud/set-profile subcommands"
```

---

## Task 9: Final verification and manual validation against the real Azure subscription

**Files:** none created or modified — this task is verification only.

**Interfaces:**
- Consumes: everything produced by Tasks 1-8.
- Produces: nothing new; confirms the whole rewrite works end to end, for the first time via the
  actual compiled `cyphercloud` binary rather than only `go test`.

- [ ] **Step 1: Full repository build and test**

Run:
```bash
export PATH="/c/Program Files/Go/bin:$PATH"
go build ./...
go test ./...
```
Expected: both succeed with zero errors.

- [ ] **Step 2: Vet and format check**

Run:
```bash
export PATH="/c/Program Files/Go/bin:$PATH"
go vet ./pkg/executor/... ./pkg/compiler/kql/... ./pkg/config/... ./cmd/cyphercloud/...
gofmt -l pkg/executor pkg/compiler/kql pkg/config cmd/cyphercloud
```
Expected: `go vet` prints nothing. `gofmt -l` prints nothing — if it lists a file, run `gofmt -w`
on it and re-check.

- [ ] **Step 3: Build the real binary**

Run:
```bash
export PATH="/c/Program Files/Go/bin:$PATH"
cd cmd/cyphercloud && go build -o cyphercloud.exe . && cd ../..
```
Expected: produces `cmd/cyphercloud/cyphercloud.exe` with no errors.

- [ ] **Step 4: Manual validation against the real Azure subscription**

Environment: the ambient `az login` session already used throughout this project's validation
(subscription `5112feb7-2329-4221-99d5-a699a4a907cb`, confirmed working in prior sub-projects).

Run each of these against the real binary (adjust the path separator/binary name for the actual
shell in use):

```bash
./cmd/cyphercloud/cyphercloud.exe --cloud azure query "MATCH (v:vm) RETURN v.name LIMIT 3" --format json
```
Expected: prints JSON with up to 3 VM names, no error.

```bash
./cmd/cyphercloud/cyphercloud.exe --cloud azure query "MATCH (v:vm)-[r:CONTAINS]->(n:nic) RETURN v.name, n.name LIMIT 3"
```
Expected: prints JSON with up to 3 rows of VM/NIC name pairs, no error. This is the query whose
`Graph` output matters most — if a manual inspection point is needed, temporarily add a debug
print of `results.Graph` in a throwaway local edit (not committed) to confirm `Nodes`/`Edges` come
back populated with real Azure resource IDs, then revert the throwaway edit before committing
anything else.

```bash
./cmd/cyphercloud/cyphercloud.exe --cloud azure query "MATCH (v:vm) RETURN COUNT{v} AS total"
```
Expected: prints a single count value, no error, `Graph` empty (verify via the same throwaway
debug-print approach as above, then revert).

For the shell, run interactively (this step cannot be scripted the same way — describe the manual
steps taken and their outcomes in the report):
```bash
./cmd/cyphercloud/cyphercloud.exe --cloud azure shell
```
Inside the shell, run two queries in sequence (e.g. `MATCH (v:vm) RETURN v.name LIMIT 2;` then
`MATCH (v:vm) RETURN COUNT{v} AS total;`), confirming both execute successfully without the shell
reconstructing a new provider between them (there is no direct observable proof of this from the
shell's output alone, but confirm no errors occur and both queries return sensible results — the
absence of a "constructing provider" delay/credential-refresh on the second query is a soft signal
worth noting either way).

Finally, run:
```bash
./cmd/cyphercloud/cyphercloud.exe config set-cloud azure --profile default
cat ~/.cyphercloud/config
```
Expected: the file's `current:` field reads `azure/default`.

Delete the built `cyphercloud.exe` binary after this step (not committed — it's a build artifact).

- [ ] **Step 5: Report**

Report PASS/FAIL for each step, including the exact output of each manual query (or the exact
error if any step failed) and whether `Graph.Nodes`/`Graph.Edges` were confirmed non-empty for the
relationship query. If any step fails, do not silently work around it — report precisely; a
failure at this stage means one of Tasks 1-8's wiring has a real defect that needs a fix round
before this plan can be considered complete.

No commit for this task beyond what Step 4 already noted to avoid (the binary). Report PASS/FAIL
for each step above.
