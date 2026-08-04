# Web Graph Improvements Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Fix the web UI's graph visualization (which has never actually worked end-to-end against the real backend) and add resource-group modeling, per-node resource-detail lookup, and per-kind icons.

**Architecture:** Two independent halves that meet at the graph JSON contract. Backend (`pkg/provider/azure`, `pkg/compiler/kql`, `pkg/executor`, `cmd/cyphercloud`) gains resource groups as a normal queryable kind plus a generic CONTAINS relationship, and a new endpoint to fetch one resource's full properties by ID. Frontend (`web/src/`) is fixed to match node/edge IDs the way the backend has actually produced them since sub-project 5 (full Azure resource IDs, not the pre-rewrite Kubernetes `Kind/Name` convention it still assumed), then gains a node-click properties panel and per-kind icons.

**Tech Stack:** Go 1.25 (backend), React 18 + TypeScript + Vite + Vitest (frontend), Azure Resource Graph (KQL), `react-force-graph-2d` (canvas-based graph rendering).

## Global Constraints

- Design doc: `docs/superpowers/specs/2026-08-04-web-graph-improvements-design.md` — read it for the *why* behind every task below; this plan only covers the *what*.
- This project is read-only by design — no task here adds any write/mutate path to Azure.
- Go tasks: `export PATH="/c/Program Files/Go/bin:$PATH"` before every `go` invocation (Windows, not on PATH by default; env vars don't persist between separate shell calls).
- Frontend tasks: the `web/` package manager is `pnpm` (`C:\Users\hmiza\AppData\Local\pnpm\pnpm`). `node_modules` is not installed yet in this checkout — the first frontend task must run `pnpm install` in `web/` before anything else. `pnpm test` runs `vitest run`; `pnpm run build` runs `tsc && vite build`.
- Canonical resource-group type string, used verbatim across both backend and frontend tasks: `Microsoft.Resources/subscriptions/resourceGroups`.
- Every new/changed function needs a real, run test — no placeholder assertions, no "smoke test that just checks no panic" where a real value can be asserted instead.

---

### Task 1: `pkg/compiler/kql` + `pkg/provider/azure` — resource groups as a queryable kind

**Files:**
- Modify: `pkg/provider/azure/resourcetypes.go`
- Modify: `pkg/compiler/kql/match.go`
- Create: `pkg/compiler/kql/table.go`
- Create: `pkg/compiler/kql/table_test.go`
- Modify: `pkg/compiler/kql/match_test.go` (only if an existing test's exact `Raw` string assertion changes — check before editing)

**Interfaces:**
- Produces: `kql.TableFor(canonicalType string) string`, `kql.StringLiteral(s string) string` (both exported wrappers, consumed by Task 3), the constant `kql.ResourceGroupType = "Microsoft.Resources/subscriptions/resourceGroups"` (consumed by Tasks 2 and 3).

Every node/relationship stage the compiler builds today hardcodes the literal KQL table name `"Resources"`. Azure Resource Graph never stores resource-group-level entities in `Resources` — those live in a separate table, `ResourceContainers`. This task makes the table name a function of the resolved canonical type, and adds `resourcegroup`/`rg` as real aliases so `MATCH (rg:resourcegroup) RETURN rg.name, rg.location` returns real data instead of nothing.

Only `compileNodeStage` (a bare `MATCH (x:kind)` with no relationship) needs to pick the table — none of the six pair-specific relationship rules in `relationships.go` can ever involve a resource group (Task 2 intercepts that case before the pair table is even consulted), so they are untouched by this task.

- [ ] **Step 1: Add the resource-group alias**

In `pkg/provider/azure/resourcetypes.go`, add to `resourceTypeAliases`:

```go
	"resourcegroup":   "Microsoft.Resources/subscriptions/resourceGroups",
	"rg":              "Microsoft.Resources/subscriptions/resourceGroups",
```
(Insert alongside the other entries, keeping the existing alignment style of the map literal.)

- [ ] **Step 2: Write the failing test for `TableFor`**

Create `pkg/compiler/kql/table_test.go`:

```go
package kql

import "testing"

func TestTableFor_ResourceGroup(t *testing.T) {
	got := TableFor(ResourceGroupType)
	if got != "ResourceContainers" {
		t.Errorf("TableFor(%q) = %q, want %q", ResourceGroupType, got, "ResourceContainers")
	}
}

func TestTableFor_ResourceGroupCaseInsensitive(t *testing.T) {
	got := TableFor("microsoft.resources/subscriptions/resourcegroups")
	if got != "ResourceContainers" {
		t.Errorf("TableFor (case-insensitive) = %q, want %q", got, "ResourceContainers")
	}
}

func TestTableFor_EverythingElseIsResources(t *testing.T) {
	cases := []string{
		"Microsoft.Compute/virtualMachines",
		"Microsoft.Network/networkInterfaces",
		"",
	}
	for _, c := range cases {
		if got := TableFor(c); got != "Resources" {
			t.Errorf("TableFor(%q) = %q, want %q", c, got, "Resources")
		}
	}
}

func TestStringLiteral_MatchesInternalEscaping(t *testing.T) {
	// StringLiteral is an exported wrapper around the package's own escaping --
	// this just confirms the wrapper actually delegates, not a re-test of escaping rules
	// (kqlstring_test.go already covers those exhaustively).
	if got, want := StringLiteral("it's a test"), kqlStringLiteral("it's a test"); got != want {
		t.Errorf("StringLiteral(...) = %q, want %q (kqlStringLiteral's own output)", got, want)
	}
}
```

- [ ] **Step 3: Run test to verify it fails**

Run: `export PATH="/c/Program Files/Go/bin:$PATH" && go test ./pkg/compiler/kql/... -run TestTableFor -v`
Expected: FAIL (build failed — `TableFor`, `ResourceGroupType`, `StringLiteral` undefined)

- [ ] **Step 4: Implement `table.go`**

Create `pkg/compiler/kql/table.go`:

```go
package kql

import "strings"

// ResourceGroupType is the canonical Azure Resource Graph type for a resource group.
// Resource groups (and subscriptions, not modeled yet) live in the ResourceContainers table,
// never in Resources, which holds only individual resources.
const ResourceGroupType = "Microsoft.Resources/subscriptions/resourceGroups"

// TableFor returns the Azure Resource Graph table a canonical resource type is queried from.
func TableFor(canonicalType string) string {
	if strings.EqualFold(canonicalType, ResourceGroupType) {
		return "ResourceContainers"
	}
	return "Resources"
}

// StringLiteral exports kqlStringLiteral for pkg/executor's GetResourceProperties, which
// builds a raw KQL query outside the normal AST-compilation path and has no other way to
// safely embed a value in KQL.
func StringLiteral(s string) string {
	return kqlStringLiteral(s)
}
```

- [ ] **Step 5: Run test to verify it passes**

Run: `export PATH="/c/Program Files/Go/bin:$PATH" && go test ./pkg/compiler/kql/... -run 'TestTableFor|TestStringLiteral' -v`
Expected: PASS, all 4 subtests

- [ ] **Step 6: Wire `TableFor` into `compileNodeStage`**

In `pkg/compiler/kql/match.go`, find:

```go
func compileNodeStage(ctx context.Context, varName, kind string, resolver ResourceTypeResolver) (string, error) {
	if kind == "" {
		return fmt.Sprintf("Resources | project %s = pack_all()", varName), nil
	}
	canonicalType, err := resolver.ResolveResourceType(ctx, kind)
	if err != nil {
		return "", fmt.Errorf("resolving resource kind %q: %w", kind, err)
	}
	return fmt.Sprintf("Resources | where type =~ %s | project %s = pack_all()",
		kqlStringLiteral(canonicalType), varName), nil
}
```

Replace with:

```go
func compileNodeStage(ctx context.Context, varName, kind string, resolver ResourceTypeResolver) (string, error) {
	if kind == "" {
		return fmt.Sprintf("Resources | project %s = pack_all()", varName), nil
	}
	canonicalType, err := resolver.ResolveResourceType(ctx, kind)
	if err != nil {
		return "", fmt.Errorf("resolving resource kind %q: %w", kind, err)
	}
	return fmt.Sprintf("%s | where type =~ %s | project %s = pack_all()",
		TableFor(canonicalType), kqlStringLiteral(canonicalType), varName), nil
}
```

A kindless node (`kind == ""`) still always uses `Resources` — there is no kind to resolve, so there is nothing to pick `ResourceContainers` from. This is an existing, documented limitation of kindless nodes, unchanged by this task.

- [ ] **Step 7: Write the failing test for the new node-stage behavior**

Add to `pkg/compiler/kql/match_test.go` (find the file's existing test function naming style and match it — likely `TestCompileNodeStage_...`):

```go
func TestCompileNodeStage_ResourceGroupUsesResourceContainers(t *testing.T) {
	stage, err := compileNodeStage(context.Background(), "rg", "resourcegroup", fakeResolver{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := `ResourceContainers | where type =~ 'Microsoft.Resources/subscriptions/resourceGroups' | project rg = pack_all()`
	if stage != want {
		t.Errorf("got:\n%s\nwant:\n%s", stage, want)
	}
}
```

If the file's existing tests use a different resolver stub than `fakeResolver{}` (check the file first — Task 2 of the CLI-wiring plan or earlier compiler tasks likely already defined one), use that existing stub instead of inventing a new one; it only needs `ResolveResourceType(ctx, "resourcegroup")` to return `("Microsoft.Resources/subscriptions/resourceGroups", nil)` — confirm the existing fake's alias table (if it hardcodes known kind→type mappings rather than delegating to the real `azure` package) already covers this, and add the mapping to it if not.

- [ ] **Step 8: Run test to verify it fails, then passes**

Run: `export PATH="/c/Program Files/Go/bin:$PATH" && go test ./pkg/compiler/kql/... -run TestCompileNodeStage_ResourceGroup -v`
Expected: FAIL before Step 6's edit is in place (it already is, from Step 6 above — if you're following steps in order this should already PASS; this step exists to confirm you didn't skip Step 6).
Expected after: PASS

- [ ] **Step 9: Run the full package suite and whole-repo build**

Run:
```bash
export PATH="/c/Program Files/Go/bin:$PATH"
go build ./...
go test ./pkg/compiler/kql/... ./pkg/provider/azure/... -v
```
Expected: both succeed, zero regressions in either package's existing tests (this task only adds code paths — `TableFor` for anything but the resource-group type returns exactly the old hardcoded `"Resources"` literal, so no existing `Raw` string assertion should change; if one does, stop and report it precisely rather than editing it to match — that would mean this task's Step 6 changed behavior for a non-resource-group case, which should not happen).

- [ ] **Step 10: Commit**

```bash
git add pkg/provider/azure/resourcetypes.go pkg/compiler/kql/table.go pkg/compiler/kql/table_test.go pkg/compiler/kql/match.go pkg/compiler/kql/match_test.go
git commit -m "feat(kql): add resourcegroup/rg kind, querying ResourceContainers"
```

---

### Task 2: `pkg/compiler/kql` — generic CONTAINS relationship (resource group ↔ any kind)

**Files:**
- Modify: `pkg/compiler/kql/relationships.go`
- Modify: `pkg/compiler/kql/relationships_test.go`

**Interfaces:**
- Consumes: `TableFor`, `ResourceGroupType`, `kqlStringLiteral` (Task 1).
- Produces: nothing new consumed by later tasks — this is a leaf change to `compileRelationship`, already generically consumed by `compileMatchClause` (`pkg/compiler/kql/compiler.go`, unmodified — it calls `compileRelationship` for any two-node-one-relationship MATCH regardless of kind, so no changes are needed there).

Unlike the six existing pair-specific rules in `relationshipTable` (each hand-written for one exact `(FromType, ToType)` pair via reference-ID joins or `mv-expand`), "resource group contains X" applies to *every* kind uniformly and needs no reference-ID lookup at all: every row Azure Resource Graph's `Resources` table returns already carries a native `resourceGroup` column (already confirmed live and unrelated to this change: `MATCH (a:aks) RETURN a.resourceGroup` already works today). The join is just `ResourceContainers.name` against `Resources.resourceGroup`, case-normalized.

- [ ] **Step 1: Write the failing tests**

Add to `pkg/compiler/kql/relationships_test.go` (match the file's existing test style/resolver stub):

```go
func TestCompileRelationship_ResourceGroupContainsVM(t *testing.T) {
	got, err := compileRelationship(context.Background(), "rg", "resourcegroup", "v", "vm", fakeResolver{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "ResourceContainers | where type =~ 'Microsoft.Resources/subscriptions/resourceGroups' | project rg = pack_all() | extend __fromKey = tolower(tostring(rg.name))" +
		" | join kind=inner (Resources | where type =~ 'Microsoft.Compute/virtualMachines' | project v = pack_all() | extend __toKey = tolower(tostring(v.resourceGroup)))" +
		" on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestCompileRelationship_VMContainsResourceGroup_SameJoinRegardlessOfSideOrder(t *testing.T) {
	// MATCH (v:vm)-[:CONTAINS]->(rg:resourcegroup) must compile to the same shape as the
	// reverse order, just with fromVar/toVar swapped to match which variable the user put on
	// which side -- CONTAINS direction is always resourcegroup -> other, regardless of which
	// side of the arrow the user wrote it on (matching this project's existing convention that
	// relationship compilation is label/direction-independent).
	got, err := compileRelationship(context.Background(), "v", "vm", "rg", "resourcegroup", fakeResolver{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "ResourceContainers | where type =~ 'Microsoft.Resources/subscriptions/resourceGroups' | project rg = pack_all() | extend __fromKey = tolower(tostring(rg.name))" +
		" | join kind=inner (Resources | where type =~ 'Microsoft.Compute/virtualMachines' | project v = pack_all() | extend __toKey = tolower(tostring(v.resourceGroup)))" +
		" on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestCompileRelationship_ResourceGroupToResourceGroup_Errors(t *testing.T) {
	_, err := compileRelationship(context.Background(), "rg1", "resourcegroup", "rg2", "resourcegroup", fakeResolver{})
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
}

func TestCompileRelationship_ExistingPairsUnaffected(t *testing.T) {
	// Regression guard: the resource-group special case must not intercept an ordinary pair.
	got, err := compileRelationship(context.Background(), "v", "vm", "n", "nic", fakeResolver{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(got, "ResourceContainers") {
		t.Errorf("ordinary vm<->nic relationship must not reference ResourceContainers, got:\n%s", got)
	}
}
```

Add `"strings"` to the test file's imports if not already present.

- [ ] **Step 2: Run tests to verify they fail**

Run: `export PATH="/c/Program Files/Go/bin:$PATH" && go test ./pkg/compiler/kql/... -run TestCompileRelationship_ResourceGroup -v`
Expected: FAIL (`compileRelationship` doesn't yet special-case resource groups — either a "no known relationship" error, or in the errors-test case, no error at all where one is now expected)

- [ ] **Step 3: Implement the generic CONTAINS rule**

In `pkg/compiler/kql/relationships.go`, add this function (place it near the other rule builders, e.g. after `joinRuleNested`):

```go
// resourceGroupContainsRule compiles the generic "resource group contains X" join. Unlike the
// pair-specific rules in relationshipTable, this works for any kind on the non-resource-group
// side, using the resourceGroup column every Resources row already carries natively --
// matched against the resource group's own name. No reference-ID lookup or mv-expand needed.
func resourceGroupContainsRule(otherType string) relationshipRule {
	return relationshipRule{
		FromType: ResourceGroupType,
		ToType:   otherType,
		Compile: func(fromVar, toVar string) string {
			fromStage := fmt.Sprintf(
				"%s | where type =~ %s | project %s = pack_all() | extend __fromKey = tolower(tostring(%s.name))",
				TableFor(ResourceGroupType), kqlStringLiteral(ResourceGroupType), fromVar, fromVar,
			)
			toStage := fmt.Sprintf(
				"%s | where type =~ %s | project %s = pack_all() | extend __toKey = tolower(tostring(%s.resourceGroup))",
				TableFor(otherType), kqlStringLiteral(otherType), toVar, toVar,
			)
			return fmt.Sprintf("%s | join kind=inner (%s) on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey",
				fromStage, toStage)
		},
	}
}
```

Then find `compileRelationship`:

```go
func compileRelationship(ctx context.Context, leftVar, leftKind, rightVar, rightKind string, resolver ResourceTypeResolver) (string, error) {
	leftType, err := resolver.ResolveResourceType(ctx, leftKind)
	if err != nil {
		return "", fmt.Errorf("resolving resource kind %q: %w", leftKind, err)
	}
	rightType, err := resolver.ResolveResourceType(ctx, rightKind)
	if err != nil {
		return "", fmt.Errorf("resolving resource kind %q: %w", rightKind, err)
	}
	rule, leftIsFrom, ok := findRelationshipRule(leftType, rightType)
	if !ok {
		return "", fmt.Errorf("no known relationship between %q and %q — supported pairs: vm<->nic, vm<->disk, nic<->subnet, nic<->publicip, subnet<->vnet, aks<->vnet", leftKind, rightKind)
	}
	if leftIsFrom {
		return rule.Compile(leftVar, rightVar), nil
	}
	return rule.Compile(rightVar, leftVar), nil
}
```

Replace with:

```go
func compileRelationship(ctx context.Context, leftVar, leftKind, rightVar, rightKind string, resolver ResourceTypeResolver) (string, error) {
	leftType, err := resolver.ResolveResourceType(ctx, leftKind)
	if err != nil {
		return "", fmt.Errorf("resolving resource kind %q: %w", leftKind, err)
	}
	rightType, err := resolver.ResolveResourceType(ctx, rightKind)
	if err != nil {
		return "", fmt.Errorf("resolving resource kind %q: %w", rightKind, err)
	}

	leftIsRG := strings.EqualFold(leftType, ResourceGroupType)
	rightIsRG := strings.EqualFold(rightType, ResourceGroupType)
	if leftIsRG && rightIsRG {
		return "", fmt.Errorf("a resource group cannot contain another resource group")
	}
	if leftIsRG {
		return resourceGroupContainsRule(rightType).Compile(leftVar, rightVar), nil
	}
	if rightIsRG {
		return resourceGroupContainsRule(leftType).Compile(rightVar, leftVar), nil
	}

	rule, leftIsFrom, ok := findRelationshipRule(leftType, rightType)
	if !ok {
		return "", fmt.Errorf("no known relationship between %q and %q — supported pairs: vm<->nic, vm<->disk, nic<->subnet, nic<->publicip, subnet<->vnet, aks<->vnet, resourcegroup<->(any kind, via CONTAINS)", leftKind, rightKind)
	}
	if leftIsFrom {
		return rule.Compile(leftVar, rightVar), nil
	}
	return rule.Compile(rightVar, leftVar), nil
}
```

Add `"strings"` to `relationships.go`'s imports if not already present.

- [ ] **Step 4: Run tests to verify they pass**

Run: `export PATH="/c/Program Files/Go/bin:$PATH" && go test ./pkg/compiler/kql/... -v`
Expected: PASS, full package — including every pre-existing test (the six pair rules are structurally untouched; only the code path *before* they're consulted changed).

- [ ] **Step 5: Run the whole-repo build**

Run: `export PATH="/c/Program Files/Go/bin:$PATH" && go build ./... && go test ./...`
Expected: clean.

- [ ] **Step 6: Commit**

```bash
git add pkg/compiler/kql/relationships.go pkg/compiler/kql/relationships_test.go
git commit -m "feat(kql): add generic resourcegroup CONTAINS relationship"
```

---

### Task 3: `pkg/executor` — `GetResourceProperties`

**Files:**
- Modify: `pkg/executor/executor.go`
- Modify: `pkg/executor/executor_test.go`

**Interfaces:**
- Consumes: `kql.TableFor`, `kql.StringLiteral` (Task 1); `provider.NativeGraphQuerier`, `provider.CompiledQuery`, `provider.Provider.ResolveResourceType` (all pre-existing, unmodified).
- Produces: `(*Executor) GetResourceProperties(ctx context.Context, kind, id string) (json.RawMessage, error)`, consumed by Task 4.

Fetches one resource's full properties by kind + full Azure resource ID, bypassing the Cypher/AST compilation path entirely (this is a single-resource lookup, not a graph query) while reusing the exact same scope-resolution and `NativeQuery` execution `Execute` already uses.

- [ ] **Step 1: Write the failing test**

Read `pkg/executor/executor_test.go` and `pkg/executor/fakes_test.go` first to see the existing `fakeProvider` test double's shape (it already implements `provider.Provider` + `provider.NativeGraphQuerier` for `Execute`'s own tests — reuse it, don't create a new one).

Add to `pkg/executor/executor_test.go`:

```go
func TestGetResourceProperties_ReturnsPropertiesColumn(t *testing.T) {
	fp := &fakeProvider{
		scopes: []provider.ScopeInfo{{ID: "sub-1", DisplayName: "Sub One"}},
		nativeQueryResult: provider.QueryResult{
			Rows: []map[string]any{
				{"properties": map[string]any{"id": "/subscriptions/sub-1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm1", "name": "vm1", "location": "eastus"}},
			},
		},
	}
	exec := New(fp, config.ProfileConfig{})

	got, err := exec.GetResourceProperties(context.Background(), "vm", "/subscriptions/sub-1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(got, &parsed); err != nil {
		t.Fatalf("result is not valid JSON: %v", err)
	}
	if parsed["name"] != "vm1" {
		t.Errorf("parsed[\"name\"] = %v, want \"vm1\"", parsed["name"])
	}

	// Confirm the query actually asked for the resource group table selection to work
	// correctly and filtered by both type and id.
	if !strings.Contains(fp.lastNativeQuery.Raw, "Resources | where type =~ 'Microsoft.Compute/virtualMachines'") {
		t.Errorf("query text missing expected type filter, got: %s", fp.lastNativeQuery.Raw)
	}
	if !strings.Contains(fp.lastNativeQuery.Raw, "where id =~") {
		t.Errorf("query text missing id filter, got: %s", fp.lastNativeQuery.Raw)
	}
}

func TestGetResourceProperties_ResourceGroupKindUsesResourceContainers(t *testing.T) {
	fp := &fakeProvider{
		scopes: []provider.ScopeInfo{{ID: "sub-1", DisplayName: "Sub One"}},
		nativeQueryResult: provider.QueryResult{
			Rows: []map[string]any{{"properties": map[string]any{"name": "rg1"}}},
		},
	}
	exec := New(fp, config.ProfileConfig{})

	_, err := exec.GetResourceProperties(context.Background(), "resourcegroup", "/subscriptions/sub-1/resourceGroups/rg1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(fp.lastNativeQuery.Raw, "ResourceContainers |") {
		t.Errorf("expected query to start with ResourceContainers, got: %s", fp.lastNativeQuery.Raw)
	}
}

func TestGetResourceProperties_NoRows_Errors(t *testing.T) {
	fp := &fakeProvider{
		scopes:            []provider.ScopeInfo{{ID: "sub-1", DisplayName: "Sub One"}},
		nativeQueryResult: provider.QueryResult{Rows: nil},
	}
	exec := New(fp, config.ProfileConfig{})

	_, err := exec.GetResourceProperties(context.Background(), "vm", "/subscriptions/sub-1/.../vm-does-not-exist")
	if err == nil {
		t.Fatal("expected an error when no matching resource is found, got nil")
	}
}
```

Check `fakeProvider`'s field names (`scopes`, `nativeQueryResult`, `lastNativeQuery` are guesses at the existing convention — read `fakes_test.go` first and match its ACTUAL field names; adjust the test above accordingly). If `fakeProvider` doesn't currently record the last `CompiledQuery` it was called with, add that capture to it (a single field write inside its `NativeQuery` method) — this is a test-double enhancement, not a production code change, and the two assertions above depend on it existing.

Add `"encoding/json"` and `"strings"` to the test file's imports if not already present.

- [ ] **Step 2: Run tests to verify they fail**

Run: `export PATH="/c/Program Files/Go/bin:$PATH" && go test ./pkg/executor/... -run TestGetResourceProperties -v`
Expected: FAIL (build failed — `GetResourceProperties` undefined)

- [ ] **Step 3: Implement `GetResourceProperties`**

In `pkg/executor/executor.go`, add (after `Execute`, and add `"encoding/json"` to imports):

```go
// GetResourceProperties fetches one resource's full properties by kind and full Azure resource
// ID, for the web UI's node-click detail view. Unlike Execute, this bypasses the Cypher/AST
// compilation path entirely -- it's a single-resource lookup, not a graph query -- but reuses
// the same scope-resolution and NativeQuery execution.
func (e *Executor) GetResourceProperties(ctx context.Context, kind, id string) (json.RawMessage, error) {
	querier, ok := e.provider.(provider.NativeGraphQuerier)
	if !ok {
		return nil, fmt.Errorf("provider does not support query execution")
	}

	canonicalType, err := e.provider.ResolveResourceType(ctx, kind)
	if err != nil {
		return nil, fmt.Errorf("resolving resource kind %q: %w", kind, err)
	}

	discovered, err := e.provider.ListScopes(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing accessible scopes: %w", err)
	}
	scope, err := config.ResolveScope(discovered, e.profileConfig, nil)
	if err != nil {
		return nil, fmt.Errorf("resolving scope: %w", err)
	}

	raw := fmt.Sprintf("%s | where type =~ %s | where id =~ %s | project properties = pack_all()",
		kql.TableFor(canonicalType), kql.StringLiteral(canonicalType), kql.StringLiteral(id))

	result, err := querier.NativeQuery(ctx, provider.CompiledQuery{Raw: raw, Scope: scope})
	if err != nil {
		return nil, fmt.Errorf("executing query: %w", err)
	}
	if len(result.Rows) == 0 {
		return nil, fmt.Errorf("resource %q not found", id)
	}

	props, ok := result.Rows[0]["properties"]
	if !ok {
		return nil, fmt.Errorf("unexpected result shape: missing properties column")
	}
	return json.Marshal(props)
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `export PATH="/c/Program Files/Go/bin:$PATH" && go test ./pkg/executor/... -v`
Expected: PASS, full package (all pre-existing `Execute` tests plus the three new ones).

- [ ] **Step 5: Run the whole-repo build**

Run: `export PATH="/c/Program Files/Go/bin:$PATH" && go build ./... && go test ./...`
Expected: clean.

- [ ] **Step 6: Commit**

```bash
git add pkg/executor/executor.go pkg/executor/executor_test.go pkg/executor/fakes_test.go
git commit -m "feat(executor): add GetResourceProperties for single-resource lookup"
```
(Only include `fakes_test.go` in the commit if Step 1 actually required changing it.)

---

### Task 4: `cmd/cyphercloud` — `GET /api/resource` endpoint

**Files:**
- Modify: `cmd/cyphercloud/api.go`
- Modify: `cmd/cyphercloud/api_test.go` (create it if it doesn't exist — check first; if handler tests for this file live somewhere else, e.g. `main_test.go`, add there instead and match its existing conventions)

**Interfaces:**
- Consumes: `(*executor.Executor).GetResourceProperties` (Task 3), `queryExecutor` interface (`cmd/cyphercloud/query.go`, sub-project 5).
- Produces: `GET /api/resource?kind=<kind>&id=<id>`, consumed by Task 6 (frontend).

- [ ] **Step 1: Extend the interface `handleResource` needs**

`queryExecutor` (declared in `query.go`) only has `Execute`. Rather than widen that interface (which `query.go`/`shell.go` also depend on and don't need this new method), declare a second, narrow interface local to `api.go`:

```go
// resourcePropertiesFetcher is the minimal interface handleResource needs -- declared
// separately from queryExecutor (query.go) since query.go/shell.go's Run/RunE don't need
// this capability and shouldn't have to satisfy it.
type resourcePropertiesFetcher interface {
	GetResourceProperties(ctx context.Context, kind, id string) (json.RawMessage, error)
}
```

`*executor.Executor` (the only real implementation `newExecutor` ever constructs) satisfies both `queryExecutor` and `resourcePropertiesFetcher` structurally, with no changes needed to `newExecutor` itself.

- [ ] **Step 2: Add `handleResource` and wire the route**

In `cmd/cyphercloud/api.go`, find `setupAPIRoutes`:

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

		if fetcher, ok := exec.(resourcePropertiesFetcher); ok {
			api.GET("/resource", handleResource(fetcher))
		}
	}
}

func handleResource(fetcher resourcePropertiesFetcher) gin.HandlerFunc {
	return func(c *gin.Context) {
		kind := c.Query("kind")
		id := c.Query("id")
		if kind == "" || id == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "both kind and id query parameters are required"})
			return
		}

		props, err := fetcher.GetResourceProperties(c.Request.Context(), kind, id)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Error fetching resource: %v", err)})
			return
		}

		c.Data(http.StatusOK, "application/json", props)
	}
}
```

The `exec.(resourcePropertiesFetcher)` type assertion exists so `setupAPIRoutes` doesn't have to widen its own `exec queryExecutor` parameter type — any `queryExecutor` that also happens to implement the fetcher (which the real `*executor.Executor` always does) gets the route registered; a test double that only implements `queryExecutor` simply won't expose `/api/resource`, which is fine for tests that don't need it.

Add `"context"` and `"encoding/json"` to `api.go`'s imports if not already present (check first — `encoding/json` is very likely already imported for `handleQuery`'s JSON marshaling).

- [ ] **Step 3: Write the test**

Find or create the test file (see the Files section above). Add:

```go
type fakeResourceFetcher struct {
	kind, id string
	props    json.RawMessage
	err      error
}

func (f *fakeResourceFetcher) Execute(ctx context.Context, ast *core.Expression) (core.QueryResult, error) {
	return core.QueryResult{}, fmt.Errorf("not used by this test")
}

func (f *fakeResourceFetcher) GetResourceProperties(ctx context.Context, kind, id string) (json.RawMessage, error) {
	f.kind, f.id = kind, id
	return f.props, f.err
}

func TestHandleResource_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fetcher := &fakeResourceFetcher{props: json.RawMessage(`{"name":"vm1"}`)}
	router := gin.New()
	setupAPIRoutes(router, fetcher)

	req := httptest.NewRequest(http.MethodGet, "/api/resource?kind=vm&id=%2Fsubscriptions%2Fsub1%2Fvm1", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", w.Code, w.Body.String())
	}
	if fetcher.kind != "vm" || fetcher.id != "/subscriptions/sub1/vm1" {
		t.Errorf("fetcher called with kind=%q id=%q", fetcher.kind, fetcher.id)
	}
	if w.Body.String() != `{"name":"vm1"}` {
		t.Errorf("body = %s, want {\"name\":\"vm1\"}", w.Body.String())
	}
}

func TestHandleResource_MissingParams(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fetcher := &fakeResourceFetcher{}
	router := gin.New()
	setupAPIRoutes(router, fetcher)

	req := httptest.NewRequest(http.MethodGet, "/api/resource?kind=vm", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
}

func TestHandleResource_FetcherError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fetcher := &fakeResourceFetcher{err: fmt.Errorf("resource not found")}
	router := gin.New()
	setupAPIRoutes(router, fetcher)

	req := httptest.NewRequest(http.MethodGet, "/api/resource?kind=vm&id=x", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", w.Code)
	}
}
```

Add `"net/http"`, `"net/http/httptest"`, `"encoding/json"`, `"context"`, `"fmt"`, and the `core`/`gin` imports this file needs to its import block if not already present — check what's already imported in whatever file you added this to.

- [ ] **Step 4: Run tests, whole-repo build**

Run:
```bash
export PATH="/c/Program Files/Go/bin:$PATH"
go build ./...
go test ./cmd/cyphercloud/... -v
go test ./...
```
Expected: all clean.

- [ ] **Step 5: Commit**

```bash
git add cmd/cyphercloud/api.go cmd/cyphercloud/api_test.go
git commit -m "feat(cli): add GET /api/resource endpoint for node-click resource details"
```
(Adjust the test-file path in this command to wherever Step 3 actually put the tests.)

---

### Task 5: `web/src/components/GraphVisualization.tsx` — fix node/link ID matching (bugs #1, #5)

**Files:**
- Modify: `web/src/components/GraphVisualization.tsx`
- Modify: `web/src/components/__tests__/GraphVisualization.test.tsx`

**Interfaces:**
- No new exports — internal fix to the `graphData` computation.

**First, environment setup (only needed once, do this before Task 5 if no later task has already done it):**
```bash
cd web && "C:\Users\hmiza\AppData\Local\pnpm\pnpm" install
```

The `graphData` `useMemo` builds each node's `id` as `` `${node.Kind}/${node.Name}` `` (the pre-rewrite Kubernetes convention) and matches links to nodes by reconstructing that same string from `link.source`/`link.target`. The backend now sets `Node.Id` and `Edge.From`/`Edge.To` to the full Azure resource ID, so this reconstruction never matches anything — no link ever finds its endpoint nodes, which is why edges never render (bug #5) and is the most likely cause of the graph "disappearing" when certain nodes are clicked (bug #1: an unlinked node's canvas coordinates can end up non-finite, and `handleNodeClick`'s zoom math then centers the viewport on `NaN`).

- [ ] **Step 1: Write the failing test**

The existing test mocks `ForceGraph2D` as an opaque placeholder that doesn't expose the `graphData` prop it receives. Extend the mock to capture it, so the `useMemo`'s actual node/link-matching output is testable.

Replace `web/src/components/__tests__/GraphVisualization.test.tsx` in full:

```tsx
import React from 'react';
import { render } from '@testing-library/react';
import { expect, test, describe, beforeEach, vi } from 'vitest';
import GraphVisualization from '../GraphVisualization';

let lastGraphDataProp: any = null;

vi.mock('react-force-graph-2d', () => ({
  __esModule: true,
  default: React.forwardRef((props: any, ref: any) => {
    lastGraphDataProp = props.graphData;
    return <div ref={ref}>Mock ForceGraph2D</div>;
  }),
}));

describe('GraphVisualization Component', () => {
  beforeEach(() => {
    vi.resetAllMocks();
    lastGraphDataProp = null;
  });

  test('renders GraphVisualization component', () => {
    const { getByTestId } = render(
      <GraphVisualization data={null} onNodeHover={() => {}} />
    );
    expect(getByTestId('graph-container')).toBeDefined();
  });

  test('matches links to nodes by full resource Id, not Kind/Name', () => {
    const graphJson = JSON.stringify({
      Nodes: [
        { Id: '/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm1', Kind: 'Microsoft.Compute/virtualMachines', Name: 'vm1' },
        { Id: '/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Network/networkInterfaces/vm1-nic', Kind: 'Microsoft.Network/networkInterfaces', Name: 'vm1-nic' },
      ],
      Edges: [
        {
          From: '/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm1',
          To: '/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Network/networkInterfaces/vm1-nic',
          Type: 'CONTAINS',
        },
      ],
    });

    render(<GraphVisualization data={graphJson} onNodeHover={() => {}} />);

    expect(lastGraphDataProp).not.toBeNull();
    expect(lastGraphDataProp.nodes).toHaveLength(2);
    expect(lastGraphDataProp.links).toHaveLength(1);

    const vmNode = lastGraphDataProp.nodes.find((n: any) => n.name === 'vm1');
    expect(vmNode.id).toBe('/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm1');

    // The regression this guards against: before the fix, neighbors/links stayed empty
    // because the node/link matching never found either endpoint.
    expect(vmNode.neighbors).toHaveLength(1);
    expect(vmNode.links).toHaveLength(1);
  });
});
```

- [ ] **Step 2: Run tests to verify the new test fails**

Run: `cd web && "C:\Users\hmiza\AppData\Local\pnpm\pnpm" test`
Expected: FAIL on the new test (`vmNode.neighbors` has length 0, not 1) — the first test (component renders) still passes, unaffected.

- [ ] **Step 3: Fix the ID matching**

In `web/src/components/GraphVisualization.tsx`, find:

```ts
      const nodes = parsedData.Nodes.map((node: any) => ({
        id: `${node.Kind}/${node.Name}`,
        dataRefId: node.Id,
        kind: node.Kind,
        name: node.Name,
      }));

      const links = parsedData.Edges.map((edge: any) => ({
        source: edge.From,
        target: edge.To,
        type: edge.Type
      }));
      // Add neighbors and links to nodes
      //@ts-ignore
      nodes.forEach(node => {
        node.neighbors = [];
        node.links = [];
      });

      //@ts-ignore
      links.forEach(link => {
        //@ts-ignore
        const sourceNode = nodes.find(node => `${node.kind}/${node.name}` === link.source);
        //@ts-ignore
        const targetNode = nodes.find(node => `${node.kind}/${node.name}` === link.target);

        if (sourceNode && targetNode) {
          sourceNode.neighbors.push(targetNode);
          targetNode.neighbors.push(sourceNode);
          sourceNode.links.push(link);
          targetNode.links.push(link);
        }
      });
```

Replace with:

```ts
      const nodes = parsedData.Nodes.map((node: any) => ({
        id: node.Id,
        kind: node.Kind,
        name: node.Name,
      }));

      const links = parsedData.Edges.map((edge: any) => ({
        source: edge.From,
        target: edge.To,
        type: edge.Type
      }));
      // Add neighbors and links to nodes
      //@ts-ignore
      nodes.forEach(node => {
        node.neighbors = [];
        node.links = [];
      });

      const nodesById = new Map(nodes.map((node: any) => [node.id, node]));

      //@ts-ignore
      links.forEach(link => {
        const sourceNode = nodesById.get(link.source);
        const targetNode = nodesById.get(link.target);

        //@ts-ignore
        if (sourceNode && targetNode) {
          //@ts-ignore
          sourceNode.neighbors.push(targetNode);
          //@ts-ignore
          targetNode.neighbors.push(sourceNode);
          //@ts-ignore
          sourceNode.links.push(link);
          //@ts-ignore
          targetNode.links.push(link);
        }
      });
```

`dataRefId` is removed — `id` now carries the same full resource ID it used to hold separately, so there's no need for a second field with the identical value. `App.tsx` (Task 6) is updated to match — it currently reads `highlightedNode.dataRefId`, which this task's removal will make a compile error in `App.tsx` (TypeScript) until Task 6 lands. **Confirm before committing this task** whether that leaves the frontend in a non-building state — if `pnpm run build` fails because of `App.tsx`'s now-stale `dataRefId` reference, that's expected and resolved by Task 6, matching this plan's own established pattern (from the CLI-wiring plan) of some tasks deliberately landing before their consumer is fixed. Note this clearly in your task report; don't work around it by leaving `dataRefId` in place as a compatibility shim.

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd web && "C:\Users\hmiza\AppData\Local\pnpm\pnpm" test`
Expected: both tests in `GraphVisualization.test.tsx` PASS. Other test files may now fail to type-check/run if they reference `dataRefId` (expected — see Step 3's note; do not fix those here, that's Task 6).

- [ ] **Step 5: Commit**

```bash
git add web/src/components/GraphVisualization.tsx web/src/components/__tests__/GraphVisualization.test.tsx
git commit -m "fix(web): match graph nodes/links by full resource Id, not Kind/Name"
```

---

### Task 6: Node click → resource properties panel (finishes bug #3, new feature)

**Files:**
- Modify: `web/src/api/queryApi.ts`
- Modify: `web/src/components/GraphVisualization.tsx`
- Modify: `web/src/App.tsx`
- Modify: `web/src/__tests__/App.test.tsx`

**Interfaces:**
- Consumes: `GET /api/resource` (Task 4).
- Produces: `GraphVisualizationProps.onNodeClick?: (node: {kind: string; id: string; name: string} | null) => void`.

Clicking a node fetches and displays that resource's full properties (Azure Portal JSON-view style) in the left panel, replacing the broken Kind-keyed `handleNodeHover` filtering that bug #3 traced to (that code filtered the *query's own row data* by a key scheme — resource-kind-as-object-key — the backend hasn't produced since sub-project 5; this task doesn't try to repair that scheme, it replaces the whole node-click data flow with a real per-resource fetch).

- [ ] **Step 1: Add the API call**

In `web/src/api/queryApi.ts`, add:

```ts
export async function fetchResourceProperties(kind: string, id: string): Promise<string> {
  const response = await fetch(`/api/resource?kind=${encodeURIComponent(kind)}&id=${encodeURIComponent(id)}`);

  if (!response.ok) {
    const data = await response.json();
    throw new Error(data.error || `Failed to fetch resource properties (status ${response.status})`);
  }

  return response.text();
}
```

(Returns the raw JSON text directly — `ResultsDisplay`, reused in Step 3 below, already expects a JSON string and parses it itself.)

- [ ] **Step 2: Add `onNodeClick` to `GraphVisualization`**

In `web/src/components/GraphVisualization.tsx`, find:

```ts
interface GraphVisualizationProps {
  data: string | null;
  onNodeHover: (highlightedNodes: Set<any>) => void;
}

const GraphVisualization = forwardRef<{ resetGraph: () => void }, GraphVisualizationProps>(({ data, onNodeHover }, ref) => {
```

Replace with:

```ts
interface GraphVisualizationProps {
  data: string | null;
  onNodeHover: (highlightedNodes: Set<any>) => void;
  onNodeClick?: (node: { kind: string; id: string; name: string } | null) => void;
}

const GraphVisualization = forwardRef<{ resetGraph: () => void }, GraphVisualizationProps>(({ data, onNodeHover, onNodeClick }, ref) => {
```

Find `handleNodeClick`:

```ts
  const handleNodeClick = useCallback((node: any, event: any) => {
    if (node) {
      const newHighlightNodes = new Set([node, ...(node.neighbors || [])]);
      setHighlightNodes(newHighlightNodes);
      setHighlightLinks(new Set(node.links || []));
      setIsHighlightLocked(true);
      onNodeHover(newHighlightNodes);

      // Zoom in on the clicked node
      const distance = 40;
      const distRatio = 1 + distance/Math.hypot(node.x, node.y, node.z);

      fgRef.current.centerAt(node.x, node.y, 1000);
      fgRef.current.zoom(5, 1000);
    } else {
      setHighlightNodes(new Set());
      setHighlightLinks(new Set());
      setIsHighlightLocked(false);
      onNodeHover(new Set());
    }
  }, [onNodeHover, fgRef]);
```

Replace with:

```ts
  const handleNodeClick = useCallback((node: any, event: any) => {
    if (node) {
      const newHighlightNodes = new Set([node, ...(node.neighbors || [])]);
      setHighlightNodes(newHighlightNodes);
      setHighlightLinks(new Set(node.links || []));
      setIsHighlightLocked(true);
      onNodeHover(newHighlightNodes);
      onNodeClick?.({ kind: node.kind, id: node.id, name: node.name });

      // Zoom in on the clicked node
      const distance = 40;
      const distRatio = 1 + distance/Math.hypot(node.x, node.y, node.z);

      fgRef.current.centerAt(node.x, node.y, 1000);
      fgRef.current.zoom(5, 1000);
    } else {
      setHighlightNodes(new Set());
      setHighlightLinks(new Set());
      setIsHighlightLocked(false);
      onNodeHover(new Set());
      onNodeClick?.(null);
    }
  }, [onNodeHover, onNodeClick, fgRef]);
```

Find `handleCanvasClick` (background click, deselects):

```ts
  const handleCanvasClick = useCallback(() => {
    if (isHighlightLocked) {
      setHighlightNodes(new Set());
      setHighlightLinks(new Set());
      setIsHighlightLocked(false);
      onNodeHover(new Set());

      // Reset zoom and center
      fgRef.current.centerAt();
      fgRef.current.zoom(1, 1000);
    }
  }, [isHighlightLocked, onNodeHover, fgRef]);
```

Replace with:

```ts
  const handleCanvasClick = useCallback(() => {
    if (isHighlightLocked) {
      setHighlightNodes(new Set());
      setHighlightLinks(new Set());
      setIsHighlightLocked(false);
      onNodeHover(new Set());
      onNodeClick?.(null);

      // Reset zoom and center
      fgRef.current.centerAt();
      fgRef.current.zoom(1, 1000);
    }
  }, [isHighlightLocked, onNodeHover, onNodeClick, fgRef]);
```

- [ ] **Step 3: Wire `App.tsx`**

In `web/src/App.tsx`, add new imports and state, near the top of `function App()`:

```ts
import { executeQuery, fetchResourceProperties, QueryResponse } from './api/queryApi';
```
(extends the existing `import { executeQuery, QueryResponse } from './api/queryApi';` line — add `fetchResourceProperties` to it.)

Add state (alongside the other `useState` calls):

```ts
  const [selectedResource, setSelectedResource] = useState<{
    kind: string;
    id: string;
    name: string;
    properties: string | null;
    loading: boolean;
    error: string | null;
  } | null>(null);
```

Add the click handler (near `handleNodeHover`):

```ts
  const handleNodeClick = useCallback((node: { kind: string; id: string; name: string } | null) => {
    if (!node) {
      setSelectedResource(null);
      return;
    }

    setSelectedResource({ kind: node.kind, id: node.id, name: node.name, properties: null, loading: true, error: null });

    fetchResourceProperties(node.kind, node.id)
      .then((properties) => {
        setSelectedResource((prev) =>
          prev && prev.id === node.id ? { ...prev, properties, loading: false } : prev
        );
      })
      .catch((err) => {
        setSelectedResource((prev) =>
          prev && prev.id === node.id ? { ...prev, error: String(err), loading: false } : prev
        );
      });
  }, []);
```

(The `prev && prev.id === node.id` guard discards a stale response if the user clicked a different node before the first fetch resolved.)

Now delete the entire old `handleNodeHover` function (it filtered by the now-nonexistent Kind-keyed `Data` shape and `dataRefId`, both removed by Task 5) — find:

```ts
  const handleNodeHover = useCallback((highlightedNodes: Set<any>) => {
    if (!originalQueryResult || !originalQueryResult.result) {
      return;
    }

    try {
      const resultData = JSON.parse(originalQueryResult.result);
      let filteredData: any;

      if (highlightedNodes.size === 0) {
        filteredData = resultData;
      } else {
        filteredData = {};
        for (const [key, value] of Object.entries(resultData)) {
          if (key !== 'aggregate' && Array.isArray(value)) {
            filteredData[key] = [];
            const highlightedNodesArr = Array.from(highlightedNodes);
            highlightedNodesArr.forEach((highlightedNode) => {
              if (highlightedNode.dataRefId === key) {
                const includedItems = value.filter((item) => item.name === highlightedNode.name);
                if (includedItems.length > 0) {
                  filteredData[key] = [...filteredData[key], ...includedItems];
                }
              }
            });
            if (filteredData[key].length === 0) {
              delete filteredData[key];
            }
          }
        }
      }

      const finalFilteredData = filterResults(filteredData);
      setFilteredResult(JSON.stringify(finalFilteredData, null, 2));
    } catch (err) {
      console.error('Error filtering results:', err);
    }
  }, [originalQueryResult, filterResults]);
```

Replace with a no-op stub matching `GraphVisualization`'s still-required `onNodeHover` prop (hover-based row-highlighting in the left panel was entirely dependent on the Kind-keyed scheme this task retires; hover still drives the *graph's own* highlight rendering inside `GraphVisualization.tsx` itself, which needs no data from `App.tsx` — only the now-removed cross-filtering into the left panel is gone):

```ts
  const handleNodeHover = useCallback((_highlightedNodes: Set<any>) => {
    // Left-panel filtering-by-hover used a resource-kind-keyed scheme the backend hasn't
    // produced since sub-project 5 (pkg/executor's row-based Data shape) -- retired here.
    // GraphVisualization's own in-canvas highlight rendering doesn't depend on this callback
    // doing anything; onNodeClick (handleNodeClick above) now drives the left panel instead.
  }, []);
```

Find the JSX rendering `ResultsDisplay` and the filter/format controls:

```tsx
            <ResultsDisplay 
              result={filteredResult} 
              error={error}
              darkTheme={darkTheme}
              format={format}
              key={`results-${queryTimestamp}`}
            />
            {hasResults && (
              <div>
```

Replace with:

```tsx
            {selectedResource ? (
              <>
                <button
                  className="back-to-results-button"
                  onClick={() => setSelectedResource(null)}
                >
                  {"← Back to query results"}
                </button>
                <ResultsDisplay
                  result={selectedResource.properties}
                  error={selectedResource.error}
                  message={selectedResource.loading ? `Loading ${selectedResource.name}...` : null}
                  darkTheme={darkTheme}
                  format="json"
                  key={`resource-${selectedResource.id}`}
                />
              </>
            ) : (
              <ResultsDisplay
                result={filteredResult}
                error={error}
                darkTheme={darkTheme}
                format={format}
                key={`results-${queryTimestamp}`}
              />
            )}
            {!selectedResource && hasResults && (
              <div>
```

(The matching closing `</div>` for the format/filter-options block below is unchanged — only its opening condition gained `!selectedResource &&`, so those controls hide while a resource's properties are shown, matching that they only apply to query result formatting.)

Find where `GraphVisualization` is rendered:

```tsx
        <div className="graph-visualization">
          <GraphVisualization 
            ref={graphRef}
            data={originalQueryResult?.graph ?? null} 
            onNodeHover={handleNodeHover}
          />
        </div>
```

Replace with:

```tsx
        <div className="graph-visualization">
          <GraphVisualization 
            ref={graphRef}
            data={originalQueryResult?.graph ?? null} 
            onNodeHover={handleNodeHover}
            onNodeClick={handleNodeClick}
          />
        </div>
```

Also, in `handleQuerySubmit`, find the two places `graphRef.current.resetGraph()` is called (query start, and the error branch) and add a `setSelectedResource(null);` right after each — a new query should always clear any previously-selected resource's properties panel. And add a small style for `.back-to-results-button` to `App.css` (a simple text/icon button, matching the existing `.toggle-button` visual style in that file — check `App.css` for its exact color/spacing conventions and match them rather than inventing new ones).

- [ ] **Step 4: Update `App.test.tsx`**

Read `web/src/__tests__/App.test.tsx` first. If it references `handleNodeHover`'s old filtering behavior or asserts on left-panel content driven by hovering, update those assertions to match the new behavior (hover no longer changes the left panel; only click does, via the new fetch). Add a new test: clicking a node (simulate via whatever mechanism the existing tests use to interact with the mocked `GraphVisualization`) triggers a call to `fetchResourceProperties` and the left panel eventually shows a "Back to query results" control. Mock `fetchResourceProperties` from `queryApi.ts` the same way `executeQuery` is already mocked in this file.

- [ ] **Step 5: Run tests**

Run: `cd web && "C:\Users\hmiza\AppData\Local\pnpm\pnpm" test`
Expected: PASS, full suite — including `GraphVisualization.test.tsx` from Task 5 (now that `App.tsx` no longer references the removed `dataRefId`, `pnpm run build`'s `tsc` step should also be clean — verify with Step 6).

- [ ] **Step 6: Whole-frontend build**

Run: `cd web && "C:\Users\hmiza\AppData\Local\pnpm\pnpm" run build`
Expected: clean (this is the first point since Task 5 where `tsc` fully type-checks again — Task 5 alone left `App.tsx`'s `dataRefId` reference dangling on purpose, as noted there).

- [ ] **Step 7: Commit**

```bash
git add web/src/api/queryApi.ts web/src/components/GraphVisualization.tsx web/src/App.tsx web/src/App.css web/src/__tests__/App.test.tsx
git commit -m "feat(web): node click fetches and shows full resource properties"
```

---

### Task 7: CSS — fix double scroll in the left panel (bug #2)

**Files:**
- Modify: `web/src/components/ResultsDisplay.css`

Three nested elements in the left panel all set `overflow-y: auto`: `.results-display` (outer), `.results-content` (middle, `flex-grow: 1`), and `.results-display pre` (innermost, the syntax-highlighted output). Only `.results-content` should own scrolling.

- [ ] **Step 1: Remove the redundant overflow declarations**

In `web/src/components/ResultsDisplay.css`, find:

```css
.results-display {
  height: 100%;
  overflow-y: auto;
  background-color: #1a1a1a;
```

Replace with:

```css
.results-display {
  height: 100%;
  overflow: hidden;
  background-color: #1a1a1a;
```

(`hidden`, not removing the property entirely — the outer container still needs to clip content to its own bounds so the absolutely-positioned blur overlays, `.left-panel-before`/`.left-panel-after`, aren't affected by scroll from a level that shouldn't have any.)

Find:

```css
.results-display pre {
  margin: 0;
  white-space: pre-wrap;
  word-wrap: break-word;
  height: 100%;
  overflow-y: auto;
  padding: 4rem 1rem !important;
```

Replace with:

```css
.results-display pre {
  margin: 0;
  white-space: pre-wrap;
  word-wrap: break-word;
  height: 100%;
  padding: 4rem 1rem !important;
```

`.results-content`'s own `overflow-y: auto` (unchanged) is now the single scroll owner.

- [ ] **Step 2: Manual verification (no automated test — this is a visual layout property)**

Run:
```bash
cd web && "C:\Users\hmiza\AppData\Local\pnpm\pnpm" run dev
```
Open the printed local URL in a browser, run any query that returns enough rows to overflow the left panel's height, and confirm exactly one scrollbar appears in that panel (not two visually stacked/nested ones). Stop the dev server after confirming (Ctrl+C).

- [ ] **Step 3: Commit**

```bash
git add web/src/components/ResultsDisplay.css
git commit -m "fix(web): remove nested overflow causing double scrollbar in left panel"
```

---

### Task 8: Icon assets + kind→icon/color mapping table

**Files:**
- Create: `web/public/icons/azure/*.svg` (26 files, copied and renamed — see Step 1)
- Create: `web/src/utils/azureIcons.ts`
- Create: `web/src/utils/__tests__/azureIcons.test.ts`

**Interfaces:**
- Produces: `iconUrlForKind(canonicalType: string): string | null`, `colorForKind(canonicalType: string): string` — both consumed by Task 9.

Copies a curated subset of the official Microsoft Azure Architecture Icons (staged at the repo-root `AzureIcons/`, gitignored — not itself part of the shipped app) into the web app's own versioned static assets, and builds the lookup tables Task 9's canvas rendering needs.

- [ ] **Step 1: Copy the icon files**

Run (from the repo root):

```bash
mkdir -p web/public/icons/azure
cp "AzureIcons/compute/10021-icon-service-Virtual-Machine.svg" web/public/icons/azure/vm.svg
cp "AzureIcons/compute/10032-icon-service-Disks.svg" web/public/icons/azure/disk.svg
cp "AzureIcons/storage/10086-icon-service-Storage-Accounts.svg" web/public/icons/azure/storage.svg
cp "AzureIcons/networking/10061-icon-service-Virtual-Networks.svg" web/public/icons/azure/vnet.svg
cp "AzureIcons/networking/10067-icon-service-Network-Security-Groups.svg" web/public/icons/azure/nsg.svg
cp "AzureIcons/networking/10069-icon-service-Public-IP-Addresses.svg" web/public/icons/azure/publicip.svg
cp "AzureIcons/networking/10062-icon-service-Load-Balancers.svg" web/public/icons/azure/loadbalancer.svg
cp "AzureIcons/networking/10080-icon-service-Network-Interfaces.svg" web/public/icons/azure/nic.svg
cp "AzureIcons/containers/10023-icon-service-Kubernetes-Services.svg" web/public/icons/azure/aks.svg
cp "AzureIcons/databases/10132-icon-service-SQL-Server.svg" web/public/icons/azure/sql.svg
cp "AzureIcons/databases/10130-icon-service-SQL-Database.svg" web/public/icons/azure/sqldb.svg
cp "AzureIcons/databases/10121-icon-service-Azure-Cosmos-DB.svg" web/public/icons/azure/cosmosdb.svg
cp "AzureIcons/security/10245-icon-service-Key-Vaults.svg" web/public/icons/azure/keyvault.svg
cp "AzureIcons/app services/10035-icon-service-App-Services.svg" web/public/icons/azure/appservice.svg
cp "AzureIcons/containers/10105-icon-service-Container-Registries.svg" web/public/icons/azure/acr.svg
cp "AzureIcons/monitor/00012-icon-service-Application-Insights.svg" web/public/icons/azure/appinsights.svg
cp "AzureIcons/management + governance/00009-icon-service-Log-Analytics-Workspaces.svg" web/public/icons/azure/logworkspace.svg
cp "AzureIcons/databases/10137-icon-service-Cache-Redis.svg" web/public/icons/azure/redis.svg
cp "AzureIcons/integration/10836-icon-service-Azure-Service-Bus.svg" web/public/icons/azure/servicebus.svg
cp "AzureIcons/analytics/00039-icon-service-Event-Hubs.svg" web/public/icons/azure/eventhub.svg
cp "AzureIcons/integration/10042-icon-service-API-Management-Services.svg" web/public/icons/azure/apim.svg
cp "AzureIcons/networking/10073-icon-service-Front-Door-and-CDN-Profiles.svg" web/public/icons/azure/cdn.svg
cp "AzureIcons/networking/10065-icon-service-Traffic-Manager-Profiles.svg" web/public/icons/azure/trafficmanager.svg
cp "AzureIcons/networking/10076-icon-service-Application-Gateways.svg" web/public/icons/azure/appgateway.svg
cp "AzureIcons/identity/10227-icon-service-Managed-Identities.svg" web/public/icons/azure/managedidentity.svg
cp "AzureIcons/general/10007-icon-service-Resource-Groups.svg" web/public/icons/azure/resourcegroup.svg
ls web/public/icons/azure | wc -l
```
Expected: the `ls | wc -l` prints `26`. If any single `cp` fails (a filename drifted since this plan was written — the source set is large and third-party), stop and report precisely which one and what's actually in that `AzureIcons/` category folder now, rather than guessing a substitute.

- [ ] **Step 2: Write the failing test**

Create `web/src/utils/__tests__/azureIcons.test.ts`:

```ts
import { describe, test, expect } from 'vitest';
import { iconUrlForKind, colorForKind } from '../azureIcons';

describe('azureIcons', () => {
  test('returns the icon URL for a known kind', () => {
    expect(iconUrlForKind('Microsoft.Compute/virtualMachines')).toBe('/icons/azure/vm.svg');
    expect(iconUrlForKind('Microsoft.ContainerService/managedClusters')).toBe('/icons/azure/aks.svg');
    expect(iconUrlForKind('Microsoft.Resources/subscriptions/resourceGroups')).toBe('/icons/azure/resourcegroup.svg');
  });

  test('is case-insensitive', () => {
    expect(iconUrlForKind('microsoft.compute/virtualmachines')).toBe('/icons/azure/vm.svg');
  });

  test('returns null for an unmapped kind', () => {
    expect(iconUrlForKind('Microsoft.Something/unmapped')).toBeNull();
  });

  test('returns a color for a known kind', () => {
    expect(colorForKind('Microsoft.Compute/virtualMachines')).toMatch(/^#[0-9a-fA-F]{6}$/);
  });

  test('returns the same default color for every unmapped kind', () => {
    const a = colorForKind('Microsoft.Something/unmapped');
    const b = colorForKind('Microsoft.SomethingElse/alsoUnmapped');
    expect(a).toBe(b);
  });
});
```

- [ ] **Step 3: Run test to verify it fails**

Run: `cd web && "C:\Users\hmiza\AppData\Local\pnpm\pnpm" test`
Expected: FAIL (`../azureIcons` module not found)

- [ ] **Step 4: Implement the mapping**

Create `web/src/utils/azureIcons.ts`:

```ts
// Maps a canonical Azure resource type (exactly as pkg/provider/azure's resourceTypeAliases
// and the QueryShape/Node.Kind the backend sends produce it) to this app's own copy of the
// official Microsoft Azure Architecture Icon for that service, and a category color used as
// the node's background in the graph view. Both keyed by canonical type, not by the several
// possible user-typed aliases (e.g. "vm"/"vms" both resolve to the same canonical type on the
// backend before ever reaching this map) -- see web/public/icons/azure/ for the icon files
// themselves, and pkg/provider/azure/resourcetypes.go for the backend's alias table this must
// stay in sync with.
const iconsByType: Record<string, string> = {
  'microsoft.compute/virtualmachines': 'vm.svg',
  'microsoft.compute/disks': 'disk.svg',
  'microsoft.storage/storageaccounts': 'storage.svg',
  'microsoft.network/virtualnetworks': 'vnet.svg',
  'microsoft.network/networksecuritygroups': 'nsg.svg',
  'microsoft.network/publicipaddresses': 'publicip.svg',
  'microsoft.network/loadbalancers': 'loadbalancer.svg',
  'microsoft.network/networkinterfaces': 'nic.svg',
  'microsoft.containerservice/managedclusters': 'aks.svg',
  'microsoft.sql/servers': 'sql.svg',
  'microsoft.sql/servers/databases': 'sqldb.svg',
  'microsoft.documentdb/databaseaccounts': 'cosmosdb.svg',
  'microsoft.keyvault/vaults': 'keyvault.svg',
  'microsoft.web/sites': 'appservice.svg',
  'microsoft.containerregistry/registries': 'acr.svg',
  'microsoft.insights/components': 'appinsights.svg',
  'microsoft.operationalinsights/workspaces': 'logworkspace.svg',
  'microsoft.cache/redis': 'redis.svg',
  'microsoft.servicebus/namespaces': 'servicebus.svg',
  'microsoft.eventhub/namespaces': 'eventhub.svg',
  'microsoft.apimanagement/service': 'apim.svg',
  'microsoft.cdn/profiles': 'cdn.svg',
  'microsoft.network/trafficmanagerprofiles': 'trafficmanager.svg',
  'microsoft.network/applicationgateways': 'appgateway.svg',
  'microsoft.managedidentity/userassignedidentities': 'managedidentity.svg',
  'microsoft.resources/subscriptions/resourcegroups': 'resourcegroup.svg',
};

const colorsByType: Record<string, string> = {
  'microsoft.compute/virtualmachines': '#0078D4',       // Azure blue (compute)
  'microsoft.compute/disks': '#0078D4',
  'microsoft.storage/storageaccounts': '#00BCF2',       // storage cyan
  'microsoft.network/virtualnetworks': '#773ADC',       // networking purple
  'microsoft.network/networksecuritygroups': '#773ADC',
  'microsoft.network/publicipaddresses': '#773ADC',
  'microsoft.network/loadbalancers': '#773ADC',
  'microsoft.network/networkinterfaces': '#773ADC',
  'microsoft.network/trafficmanagerprofiles': '#773ADC',
  'microsoft.network/applicationgateways': '#773ADC',
  'microsoft.cdn/profiles': '#773ADC',
  'microsoft.containerservice/managedclusters': '#326CE5', // containers/Kubernetes blue
  'microsoft.containerregistry/registries': '#326CE5',
  'microsoft.sql/servers': '#00A4EF',                    // databases light blue
  'microsoft.sql/servers/databases': '#00A4EF',
  'microsoft.documentdb/databaseaccounts': '#00A4EF',
  'microsoft.cache/redis': '#00A4EF',
  'microsoft.keyvault/vaults': '#FFB900',                // security amber
  'microsoft.managedidentity/userassignedidentities': '#FFB900',
  'microsoft.web/sites': '#7FBA00',                      // app services green
  'microsoft.insights/components': '#8661C5',            // monitor violet
  'microsoft.operationalinsights/workspaces': '#8661C5',
  'microsoft.servicebus/namespaces': '#EA7100',          // integration orange
  'microsoft.eventhub/namespaces': '#EA7100',
  'microsoft.apimanagement/service': '#EA7100',
  'microsoft.resources/subscriptions/resourcegroups': '#5E5E5E', // general/management gray
};

const DEFAULT_COLOR = '#aaaaaa';

function normalize(canonicalType: string): string {
  return canonicalType.toLowerCase();
}

export function iconUrlForKind(canonicalType: string): string | null {
  const filename = iconsByType[normalize(canonicalType)];
  return filename ? `/icons/azure/${filename}` : null;
}

export function colorForKind(canonicalType: string): string {
  return colorsByType[normalize(canonicalType)] ?? DEFAULT_COLOR;
}
```

- [ ] **Step 5: Run tests to verify they pass**

Run: `cd web && "C:\Users\hmiza\AppData\Local\pnpm\pnpm" test`
Expected: PASS, full suite.

- [ ] **Step 6: Commit**

```bash
git add web/public/icons/azure web/src/utils/azureIcons.ts web/src/utils/__tests__/azureIcons.test.ts
git commit -m "feat(web): add per-kind Azure icon and color lookup tables"
```

---

### Task 9: `GraphVisualization.tsx` — render icons on nodes

**Files:**
- Modify: `web/src/components/GraphVisualization.tsx`
- Modify: `web/src/components/__tests__/GraphVisualization.test.tsx`

**Interfaces:**
- Consumes: `iconUrlForKind`, `colorForKind` (Task 8).

Draws the mapped icon centered on top of the existing colored circle (kept as background, now colored by Azure service category instead of the Kubernetes-era `getNodeColor` map that matched nothing). A kind with no mapped icon keeps today's fallback rendering (gray circle + letter abbreviation) untouched.

- [ ] **Step 1: Write the failing test**

Icons are loaded via the browser's `Image` API, which `jsdom` (the test environment) doesn't render pixels for but does support constructing/loading. Add to `web/src/components/__tests__/GraphVisualization.test.tsx` (after the existing tests, same file from Task 5):

```tsx
import { colorForKind } from '../../utils/azureIcons';

// ...(keep the existing imports/mock/describe block from Task 5, add this test inside it)

  test('nodeCanvasObject draws the mapped color for a known kind without throwing', () => {
    const graphJson = JSON.stringify({
      Nodes: [{ Id: '/subscriptions/sub1/rg1/providers/Microsoft.Compute/virtualMachines/vm1', Kind: 'Microsoft.Compute/virtualMachines', Name: 'vm1' }],
      Edges: [],
    });

    render(<GraphVisualization data={graphJson} onNodeHover={() => {}} />);

    // nodeCanvasObject itself isn't invoked by the mocked ForceGraph2D (it never calls the
    // callback props it receives), so this test only exercises that getNodeColor/icon lookup
    // for a real Azure kind doesn't throw and resolves to the same color azureIcons.ts would
    // give directly -- the canvas-drawing behavior itself is covered by manual verification
    // (Step 3 below), since jsdom has no real canvas rendering to assert pixels against.
    expect(colorForKind('Microsoft.Compute/virtualMachines')).toBe('#0078D4');
  });
```

(This test is intentionally light — it exists to catch an import/wiring mistake, e.g. a typo in the import path, not to verify pixels. The real verification for this task is manual, Step 3.)

- [ ] **Step 2: Wire icon rendering into `nodeCanvasObject`**

In `web/src/components/GraphVisualization.tsx`:

Add imports at the top:
```ts
import { iconUrlForKind, colorForKind } from '../utils/azureIcons';
```

Replace `getNodeColor`:

```ts
  // Define distinct colors for different node kinds
  const getNodeColor = useCallback((node: any) => {
    // Vibrant color palette for different node kinds
    const colorMap: {[key: string]: string} = {
      'Pod': '#4285F4',         // Google Blue
      'Service': '#34A853',     // Google Green
      'Deployment': '#FBBC05',  // Google Yellow
      'StatefulSet': '#EA4335', // Google Red
      'ConfigMap': '#8E44AD',   // Purple
      'Secret': '#F39C12',      // Orange
      'PersistentVolumeClaim': '#1ABC9C', // Turquoise
      'Ingress': '#E74C3C',     // Bright Red
      'Job': '#3498DB',         // Light Blue
      'CronJob': '#2ECC71',     // Emerald
      'Namespace': '#9B59B6',   // Amethyst
      'ReplicaSet': '#E67E22',  // Carrot
      'DaemonSet': '#16A085',   // Green Sea
      'Endpoint': '#2980B9',    // Belize Hole
      'Node': '#F1C40F',        // Sunflower
    };
    
    return colorMap[node.kind] || (theme === 'dark' ? '#5555aa' : '#aaaaaa');
  }, [theme]);
```

with:

```ts
  const getNodeColor = useCallback((node: any) => {
    return colorForKind(node.kind);
  }, []);
```

Add an icon cache and preload helper, alongside the other `useState`/`useRef` declarations near the top of the component:

```ts
  const iconImageCache = useRef<Map<string, HTMLImageElement>>(new Map());

  const getNodeIcon = useCallback((kind: string): HTMLImageElement | null => {
    const cache = iconImageCache.current;
    if (cache.has(kind)) {
      return cache.get(kind) || null;
    }
    const url = iconUrlForKind(kind);
    if (!url) {
      cache.set(kind, null as any); // remember "no icon for this kind" too, so we don't re-check every frame
      return null;
    }
    const img = new Image();
    img.src = url;
    cache.set(kind, img);
    return img; // may still be loading; drawImage on an unloaded Image silently no-ops, which is fine --
                // the next redraw (force-graph redraws continuously during simulation) picks it up once loaded
  }, []);
```

In `nodeCanvasObject`, find the section right after the existing circle-fill code (after `ctx.fill();` and before the "Draw highlight ring if needed" comment):

```ts
    ctx.fill();

    // Draw highlight ring if needed
```

Replace with:

```ts
    ctx.fill();

    // Draw the per-kind icon on top of the circle, if one is mapped for this kind
    const icon = getNodeIcon(node.kind);
    if (icon && icon.complete && icon.naturalWidth > 0) {
      const iconSize = NODE_R * 1.3; // slightly larger than the circle's radius, centered
      ctx.drawImage(icon, x - iconSize / 2, y - iconSize / 2, iconSize, iconSize);
    }

    // Draw highlight ring if needed
```

- [ ] **Step 3: Manual verification (icon rendering can't be asserted from jsdom)**

Run:
```bash
cd web && "C:\Users\hmiza\AppData\Local\pnpm\pnpm" run dev
```
Open the printed local URL, run a query that returns at least one `vm` and one other mapped kind (e.g. `MATCH (v:vm)-[r:CONTAINS]->(n:nic) RETURN v.name, n.name LIMIT 3`), and confirm nodes render with their Azure icon on a colored background instead of a plain gray circle. Try a kind with no mapped icon too (if one exists among your test data) and confirm it still falls back to a colored circle + letter abbreviation, not a broken image or a crash. Stop the dev server after confirming.

- [ ] **Step 4: Run tests**

Run: `cd web && "C:\Users\hmiza\AppData\Local\pnpm\pnpm" test`
Expected: PASS, full suite.

- [ ] **Step 5: Commit**

```bash
git add web/src/components/GraphVisualization.tsx web/src/components/__tests__/GraphVisualization.test.tsx
git commit -m "feat(web): render per-kind Azure icons on graph nodes"
```

---

### Task 10: Final verification

**Files:** none created or modified — verification only.

**Interfaces:**
- Consumes: everything from Tasks 1-9.

This is the first point in this plan where the whole stack (Go backend + React frontend) is verified together, including — critically — an actual browser session against the real backend, which sub-project 5 never did and is exactly how bugs #1/#2/#3/#5 went undetected for an entire prior plan.

- [ ] **Step 1: Full backend build and test**

```bash
export PATH="/c/Program Files/Go/bin:$PATH"
go build ./...
go test ./...
go vet ./...
gofmt -l pkg/compiler/kql pkg/provider/azure pkg/executor cmd/cyphercloud
```
Expected: all clean.

- [ ] **Step 2: Full frontend build and test**

```bash
cd web
"C:\Users\hmiza\AppData\Local\pnpm\pnpm" test
"C:\Users\hmiza\AppData\Local\pnpm\pnpm" run build
```
Expected: both clean.

- [ ] **Step 3: Live end-to-end verification through an actual browser**

Build the CLI and start the web server:
```bash
export PATH="/c/Program Files/Go/bin:$PATH"
cd cmd/cyphercloud && go build -o cyphercloud.exe . && cd ../..
az account show --query "{name:name, id:id}" -o tsv
./cmd/cyphercloud/cyphercloud.exe --cloud azure web
```
Open the printed local URL in a real browser (not curl — this must exercise the actual rendered graph). Run, in order:

1. `MATCH (v:vm) RETURN v.name LIMIT 3` — confirm results appear in the left panel, nodes appear in the graph with icons and colors, no console errors.
2. `MATCH (v:vm)-[r:CONTAINS]->(n:nic) RETURN v.name, n.name LIMIT 3` — confirm relationship **lines are visible** between nodes (bug #5), and clicking a node **does not** make the graph disappear (bug #1).
3. Click a node — confirm the left panel switches to that resource's full JSON properties (bug #3 / Task 6's feature) with no double scrollbar (bug #2 / Task 7) when the content is long enough to scroll.
4. `MATCH (rg:resourcegroup)-[:CONTAINS]->(v:vm) RETURN rg.name, v.name LIMIT 5` — confirm real resource-group names come back (Task 1/2's feature).
5. `MATCH (rg:resourcegroup) RETURN rg.name, rg.location LIMIT 3` — confirm resource groups are independently queryable with real properties, not just via a relationship.

Stop the server (Ctrl+C) and delete `cmd/cyphercloud/cyphercloud.exe` afterward (gitignored build artifact, never committed).

- [ ] **Step 4: Report**

Report PASS/FAIL for each of the above 5 checks, with the exact query and a description of what was actually seen (screenshots are not required but a precise description is — "nodes rendered with icons, 2 edges visible between vm1→nic1 and vm2→nic2, clicking vm1 showed its full JSON with location/tags/vmSize, one scrollbar" is the right level of detail). If any check fails, do not silently work around it — that means one of Tasks 1-9 has a real defect needing a fix round before this plan is complete, the same standard the CLI-wiring plan's own Task 9 held itself to.

No commit for this task beyond what Step 3 already says not to commit (the binary).
