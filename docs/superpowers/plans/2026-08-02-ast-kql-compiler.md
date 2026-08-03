# AST→KQL Compiler Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Implement `pkg/compiler/kql`, a standalone package that compiles an already-parsed
Cypher-like AST (`pkg/core`'s `*Expression`) into the KQL query text consumed by the Azure
provider's `NativeQuery`.

**Architecture:** One entry point, `Compile(ctx, ast, scope, resolver)`, dispatching to four
focused compilation units: node-kind filters (`match.go`), a small hand-mapped relationship→join
table (`relationships.go`), WHERE/inline-property predicates (`where.go`), and RETURN projection
(`return.go`). Every MATCH variable is bound to one `pack_all()`'d dynamic-object KQL column named
after its Cypher variable, so `v.name`-style JsonPaths compile to literal KQL property access with
no name-mapping bookkeeping.

**Tech Stack:** Go 1.25 (matches the rest of this module — see `pkg/provider/azure`'s Task 1),
`pkg/core` (AST types, read-only), `pkg/provider` (`Scope`/`CompiledQuery`, read-only).

## Global Constraints

- Go module: `github.com/TrimTechBr/cyphercloud` (go 1.25.0).
- New package `pkg/compiler/kql` imports `pkg/core` and `pkg/provider` only. Nothing in
  `pkg/core`, `pkg/provider`, or `pkg/provider/azure` is modified by this plan — this is a purely
  additive, standalone package. No changes to `pkg/core/engine.go` or `cmd/cyphercloud` (wiring is
  sub-project 5).
- `CREATE`/`SET`/`DELETE` clauses always produce a "CypherCloud is read-only" compile error —
  never attempt to compile them.
- A `MatchClause` compiles only if it has exactly one node with zero relationships, or exactly two
  nodes with exactly one relationship between them. Any other shape (0 nodes, 3+ nodes, 2+
  relationships) is an "unsupported query shape" compile error.
- `SubMatch` filters (`Filter.Type == "SubMatch"`) always produce a "not yet supported" compile
  error — never attempt to compile them.
- Relationship lookup in the 6-entry table is order-independent (checks both `(A,B)` and `(B,A)`)
  and ignores the relationship's `Kind` label text entirely — direction (`->`/`<-`) is never
  consulted.
- Every join template's scratch columns use distinct, explicit `$left.X == $right.Y`-style names
  per side — never KQL's same-name-column join shorthand — and are removed via `project-away`
  before control returns to WHERE/RETURN compilation. Exact scratch column names are given
  per-task below; use them verbatim so the exact-string tests in this plan pass.
- Every package file must be fully unit-testable without network access — a fake
  `ResourceTypeResolver` (built in Task 1, reused by every later task) stands in for any real
  provider.
- Test assertions in this plan use exact string comparison against the compiled KQL, not substring
  matching — the templates below are precise for exactly this reason.

---

## File Structure

```
pkg/compiler/kql/
  compiler.go          # Compile() entry point, top-level clause dispatch, compileMatchClause
  match.go             # ResourceTypeResolver interface, compileNodeStage (node-kind filters)
  relationships.go     # relationshipRule, the 6-entry table, lookup, compileRelationship
  where.go             # WHERE/inline-property predicate compilation, temporal expressions
  return.go            # RETURN -> project/summarize/order by/take/skip compilation
  kqlstring.go         # KQL string-literal escaping (local to this package)
  fakes_test.go        # fakeResolver, shared by every *_test.go in this package
  match_test.go
  relationships_test.go
  where_test.go
  return_test.go
  compiler_test.go
```

Every Bash command below must be run with Go on PATH — this environment does not have it there by
default:

```bash
export PATH="/c/Program Files/Go/bin:$PATH"
```

---

## Task 1: Package scaffolding — KQL string escaping, node-kind compilation, shared test fake

**Files:**
- Create: `pkg/compiler/kql/kqlstring.go`
- Create: `pkg/compiler/kql/match.go`
- Create: `pkg/compiler/kql/fakes_test.go`
- Create: `pkg/compiler/kql/kqlstring_test.go`
- Create: `pkg/compiler/kql/match_test.go`

**Interfaces:**
- Consumes: nothing from earlier tasks (this is the first task).
- Produces (used by every later task): `func kqlStringLiteral(s string) string`;
  `type ResourceTypeResolver interface { ResolveResourceType(ctx context.Context, kind string) (string, error) }`;
  `func compileNodeStage(ctx context.Context, varName, kind string, resolver ResourceTypeResolver) (string, error)`;
  the shared test double `type fakeResolver struct { types map[string]string; err error }` with
  method `ResolveResourceType(ctx context.Context, kind string) (string, error)`.

- [ ] **Step 1: Write the failing tests**

Create `pkg/compiler/kql/kqlstring_test.go`:

```go
package kql

import "testing"

func TestKqlStringLiteral_EscapesQuotesAndBackslashes(t *testing.T) {
	cases := []struct{ in, want string }{
		{`plain`, `'plain'`},
		{`O'Brien`, `'O\'Brien'`},
		{`back\slash`, `'back\\slash'`},
	}
	for _, c := range cases {
		got := kqlStringLiteral(c.in)
		if got != c.want {
			t.Errorf("kqlStringLiteral(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
```

Create `pkg/compiler/kql/fakes_test.go`:

```go
package kql

import (
	"context"
	"fmt"
)

// fakeResolver is the shared ResourceTypeResolver test double for this package.
type fakeResolver struct {
	types map[string]string
	err   error
}

func (f *fakeResolver) ResolveResourceType(ctx context.Context, kind string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	t, ok := f.types[kind]
	if !ok {
		return "", fmt.Errorf("fakeResolver: unknown kind %q", kind)
	}
	return t, nil
}
```

Create `pkg/compiler/kql/match_test.go`:

```go
package kql

import (
	"context"
	"errors"
	"testing"
)

func TestCompileNodeStage_WithKind(t *testing.T) {
	resolver := &fakeResolver{types: map[string]string{"vm": "Microsoft.Compute/virtualMachines"}}
	got, err := compileNodeStage(context.Background(), "v", "vm", resolver)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Resources | where type =~ 'Microsoft.Compute/virtualMachines' | project v = pack_all()"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileNodeStage_Kindless(t *testing.T) {
	resolver := &fakeResolver{}
	got, err := compileNodeStage(context.Background(), "x", "", resolver)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Resources | project x = pack_all()"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileNodeStage_ResolveError(t *testing.T) {
	resolver := &fakeResolver{err: errors.New("boom")}
	_, err := compileNodeStage(context.Background(), "v", "vm", resolver)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./pkg/compiler/kql/... -v`
Expected: FAIL (build fails — package `pkg/compiler/kql` doesn't exist yet, no `go.mod` entry
needed since it's an internal package, not an external dependency)

- [ ] **Step 3: Implement `kqlstring.go`**

```go
package kql

import "strings"

// kqlStringLiteral escapes a value for safe embedding in a KQL string literal.
// Backslashes are escaped before quotes so the two replacements don't interact.
func kqlStringLiteral(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}
```

- [ ] **Step 4: Implement `match.go`**

```go
package kql

import (
	"context"
	"fmt"
)

// ResourceTypeResolver maps a user-typed kind (e.g. "vm") to a cloud's canonical
// resource type string. provider.Provider already satisfies this interface.
type ResourceTypeResolver interface {
	ResolveResourceType(ctx context.Context, kind string) (string, error)
}

// compileNodeStage returns the KQL pipeline stage(s) that bind varName to a
// pack_all()'d resource object, filtered by kind if kind is non-empty (a
// kindless node still gets bound, just without a type filter).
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

- [ ] **Step 5: Run tests to verify they pass**

Run: `go test ./pkg/compiler/kql/... -v`
Expected: PASS (all tests in this task)

- [ ] **Step 6: Commit**

```bash
git add pkg/compiler/kql/kqlstring.go pkg/compiler/kql/match.go pkg/compiler/kql/fakes_test.go pkg/compiler/kql/kqlstring_test.go pkg/compiler/kql/match_test.go
git commit -m "feat(kql): add package scaffolding, string escaping, and node-kind compilation"
```

---

## Task 2: Relationship table and join compilation

**Files:**
- Create: `pkg/compiler/kql/relationships.go`
- Create: `pkg/compiler/kql/relationships_test.go`

**Interfaces:**
- Consumes: `kqlStringLiteral` (Task 1), `ResourceTypeResolver` (Task 1), `fakeResolver` (Task 1).
- Produces: `type relationshipRule struct { FromType, ToType string; Compile func(fromVar, toVar string) string }`;
  `func compileRelationship(ctx context.Context, leftVar, leftKind, rightVar, rightKind string, resolver ResourceTypeResolver) (string, error)`.

Every join template below uses **exactly** these scratch column names — do not rename them, the
tests in this task assert the exact resulting string.

- [ ] **Step 1: Write the failing tests**

Create `pkg/compiler/kql/relationships_test.go`:

```go
package kql

import (
	"context"
	"testing"
)

func vmNicResolver() *fakeResolver {
	return &fakeResolver{types: map[string]string{
		"vm":       "Microsoft.Compute/virtualMachines",
		"nic":      "Microsoft.Network/networkInterfaces",
		"disk":     "Microsoft.Compute/disks",
		"subnet":   "Microsoft.Network/virtualNetworks/subnets",
		"publicip": "Microsoft.Network/publicIPAddresses",
		"vnet":     "Microsoft.Network/virtualNetworks",
		"aks":      "Microsoft.ContainerService/managedClusters",
	}}
}

func TestCompileRelationship_VmToNic(t *testing.T) {
	got, err := compileRelationship(context.Background(), "v", "vm", "n", "nic", vmNicResolver())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Resources | where type =~ 'Microsoft.Compute/virtualMachines' | project v = pack_all() | mv-expand ref = v.properties.networkProfile.networkInterfaces | extend __fromKey = tostring(ref.id) | join kind=inner (Resources | where type =~ 'Microsoft.Network/networkInterfaces' | project n = pack_all() | extend __toKey = tostring(n.id)) on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey, ref"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestCompileRelationship_VmToDisk(t *testing.T) {
	got, err := compileRelationship(context.Background(), "v", "vm", "d", "disk", vmNicResolver())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Resources | where type =~ 'Microsoft.Compute/virtualMachines' | project v = pack_all() | extend __fromKey = tostring(v.properties.storageProfile.osDisk.managedDisk.id) | join kind=inner (Resources | where type =~ 'Microsoft.Compute/disks' | project d = pack_all() | extend __toKey = tostring(d.id)) on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestCompileRelationship_NicToSubnet(t *testing.T) {
	got, err := compileRelationship(context.Background(), "n", "nic", "s", "subnet", vmNicResolver())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Resources | where type =~ 'Microsoft.Network/networkInterfaces' | project n = pack_all() | mv-expand item = n.properties.ipConfigurations | extend __fromKey = tostring(item.properties.subnet.id) | where isnotempty(__fromKey) | join kind=inner (Resources | where type =~ 'Microsoft.Network/virtualNetworks/subnets' | project s = pack_all() | extend __toKey = tostring(s.id)) on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey, item"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestCompileRelationship_NicToPublicIP(t *testing.T) {
	got, err := compileRelationship(context.Background(), "n", "nic", "p", "publicip", vmNicResolver())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Resources | where type =~ 'Microsoft.Network/networkInterfaces' | project n = pack_all() | mv-expand item = n.properties.ipConfigurations | extend __fromKey = tostring(item.properties.publicIPAddress.id) | where isnotempty(__fromKey) | join kind=inner (Resources | where type =~ 'Microsoft.Network/publicIPAddresses' | project p = pack_all() | extend __toKey = tostring(p.id)) on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey, item"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestCompileRelationship_SubnetToVnet(t *testing.T) {
	got, err := compileRelationship(context.Background(), "s", "subnet", "v", "vnet", vmNicResolver())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := `Resources | where type =~ 'Microsoft.Network/virtualNetworks/subnets' | project s = pack_all() | extend __fromKey = substring(tostring(s.id), 0, indexof(tostring(s.id), "/subnets/")) | join kind=inner (Resources | where type =~ 'Microsoft.Network/virtualNetworks' | project v = pack_all() | extend __toKey = tostring(v.id)) on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey`
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestCompileRelationship_AksToVnet(t *testing.T) {
	got, err := compileRelationship(context.Background(), "a", "aks", "v", "vnet", vmNicResolver())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := `Resources | where type =~ 'Microsoft.ContainerService/managedClusters' | project a = pack_all() | mv-expand pool = a.properties.agentPoolProfiles | extend __aksSubnetKey = tostring(pool.vnetSubnetID) | where isnotempty(__aksSubnetKey) | join kind=inner (Resources | where type =~ 'Microsoft.Network/virtualNetworks/subnets' | extend __subnetKey2 = id, __subnetVnetKey = substring(id, 0, indexof(id, "/subnets/")) | project __subnetKey2, __subnetVnetKey) on $left.__aksSubnetKey == $right.__subnetKey2 | join kind=inner (Resources | where type =~ 'Microsoft.Network/virtualNetworks' | project v = pack_all() | extend __toKey = tostring(v.id)) on $left.__subnetVnetKey == $right.__toKey | project-away __aksSubnetKey, __subnetKey2, __subnetVnetKey, __toKey, pool`
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestCompileRelationship_ReversedOrderStillMatches(t *testing.T) {
	// (n:nic)-[:X]->(v:vm) — nic first, vm second — must compile the SAME
	// underlying vm->nic rule, with the vm side correctly treated as "from".
	got, err := compileRelationship(context.Background(), "n", "nic", "v", "vm", vmNicResolver())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Resources | where type =~ 'Microsoft.Compute/virtualMachines' | project v = pack_all() | mv-expand ref = v.properties.networkProfile.networkInterfaces | extend __fromKey = tostring(ref.id) | join kind=inner (Resources | where type =~ 'Microsoft.Network/networkInterfaces' | project n = pack_all() | extend __toKey = tostring(n.id)) on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey, ref"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestCompileRelationship_UnknownPair(t *testing.T) {
	_, err := compileRelationship(context.Background(), "v", "vm", "aks", "aks", vmNicResolver())
	if err == nil {
		t.Fatal("expected error for an unmapped relationship pair, got nil")
	}
}

func TestCompileRelationship_ResolveErrorPropagates(t *testing.T) {
	resolver := &fakeResolver{err: errFakeResolve}
	_, err := compileRelationship(context.Background(), "v", "vm", "n", "nic", resolver)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
```

Add this small sentinel to `pkg/compiler/kql/fakes_test.go` (append, don't replace the existing
content from Task 1) so `TestCompileRelationship_ResolveErrorPropagates` above has an error value
to use:

```go
var errFakeResolve = fmt.Errorf("fakeResolver: forced error")
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./pkg/compiler/kql/... -run TestCompileRelationship -v`
Expected: FAIL (build fails — `compileRelationship` undefined)

- [ ] **Step 3: Implement `relationships.go`**

```go
package kql

import (
	"context"
	"fmt"
)

// relationshipRule compiles the join for one canonical-type pair. Compile takes
// the actual Cypher variable names from the query being compiled (the table
// itself only ever deals in canonical types, never variable names) and returns
// the full join pipeline, with fromVar as the side the rule's own FromType
// filters and toVar as the ToType side.
type relationshipRule struct {
	FromType string
	ToType   string
	Compile  func(fromVar, toVar string) string
}

// joinRule builds a rule for the common shape: filter FromType, derive a join
// key from refPath (mv-expanding first if it's an array of {id: ...} objects),
// join against a filtered ToType.
func joinRule(fromType, toType, refPath string, isArray bool) relationshipRule {
	return relationshipRule{
		FromType: fromType,
		ToType:   toType,
		Compile: func(fromVar, toVar string) string {
			var fromStage string
			if isArray {
				fromStage = fmt.Sprintf(
					"Resources | where type =~ %s | project %s = pack_all() | mv-expand ref = %s.%s | extend __fromKey = tostring(ref.id)",
					kqlStringLiteral(fromType), fromVar, fromVar, refPath,
				)
			} else {
				fromStage = fmt.Sprintf(
					"Resources | where type =~ %s | project %s = pack_all() | extend __fromKey = tostring(%s.%s.id)",
					kqlStringLiteral(fromType), fromVar, fromVar, refPath,
				)
			}
			toStage := fmt.Sprintf(
				"Resources | where type =~ %s | project %s = pack_all() | extend __toKey = tostring(%s.id)",
				kqlStringLiteral(toType), toVar, toVar,
			)
			cleanup := "__fromKey, __toKey"
			if isArray {
				cleanup += ", ref"
			}
			return fmt.Sprintf("%s | join kind=inner (%s) on $left.__fromKey == $right.__toKey | project-away %s",
				fromStage, toStage, cleanup)
		},
	}
}

// joinRuleNested builds a rule where the array element's id is nested one
// level deeper than the element itself (e.g. ipConfig.properties.subnet.id,
// not ipConfig.id) — arrayPath is the array field, nestedIdPath is the path
// from each array element to the id.
func joinRuleNested(fromType, toType, arrayPath, nestedIdPath string) relationshipRule {
	return relationshipRule{
		FromType: fromType,
		ToType:   toType,
		Compile: func(fromVar, toVar string) string {
			fromStage := fmt.Sprintf(
				"Resources | where type =~ %s | project %s = pack_all() | mv-expand item = %s.%s | extend __fromKey = tostring(item.%s) | where isnotempty(__fromKey)",
				kqlStringLiteral(fromType), fromVar, fromVar, arrayPath, nestedIdPath,
			)
			toStage := fmt.Sprintf(
				"Resources | where type =~ %s | project %s = pack_all() | extend __toKey = tostring(%s.id)",
				kqlStringLiteral(toType), toVar, toVar,
			)
			return fmt.Sprintf("%s | join kind=inner (%s) on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey, item",
				fromStage, toStage)
		},
	}
}

var subnetToVnetRule = relationshipRule{
	FromType: "Microsoft.Network/virtualNetworks/subnets",
	ToType:   "Microsoft.Network/virtualNetworks",
	Compile: func(fromVar, toVar string) string {
		fromStage := fmt.Sprintf(
			`Resources | where type =~ %s | project %s = pack_all() | extend __fromKey = substring(tostring(%s.id), 0, indexof(tostring(%s.id), "/subnets/"))`,
			kqlStringLiteral("Microsoft.Network/virtualNetworks/subnets"), fromVar, fromVar, fromVar,
		)
		toStage := fmt.Sprintf(
			"Resources | where type =~ %s | project %s = pack_all() | extend __toKey = tostring(%s.id)",
			kqlStringLiteral("Microsoft.Network/virtualNetworks"), toVar, toVar,
		)
		return fmt.Sprintf("%s | join kind=inner (%s) on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey",
			fromStage, toStage)
	},
}

var aksToVnetRule = relationshipRule{
	FromType: "Microsoft.ContainerService/managedClusters",
	ToType:   "Microsoft.Network/virtualNetworks",
	Compile: func(fromVar, toVar string) string {
		fromStage := fmt.Sprintf(
			"Resources | where type =~ %s | project %s = pack_all() | mv-expand pool = %s.properties.agentPoolProfiles | extend __aksSubnetKey = tostring(pool.vnetSubnetID) | where isnotempty(__aksSubnetKey)",
			kqlStringLiteral("Microsoft.ContainerService/managedClusters"), fromVar, fromVar,
		)
		subnetStage := `Resources | where type =~ 'Microsoft.Network/virtualNetworks/subnets' | extend __subnetKey2 = id, __subnetVnetKey = substring(id, 0, indexof(id, "/subnets/")) | project __subnetKey2, __subnetVnetKey`
		toStage := fmt.Sprintf(
			"Resources | where type =~ %s | project %s = pack_all() | extend __toKey = tostring(%s.id)",
			kqlStringLiteral("Microsoft.Network/virtualNetworks"), toVar, toVar,
		)
		return fmt.Sprintf(
			"%s | join kind=inner (%s) on $left.__aksSubnetKey == $right.__subnetKey2 | join kind=inner (%s) on $left.__subnetVnetKey == $right.__toKey | project-away __aksSubnetKey, __subnetKey2, __subnetVnetKey, __toKey, pool",
			fromStage, subnetStage, toStage,
		)
	},
}

var relationshipTable = []relationshipRule{
	joinRule("Microsoft.Compute/virtualMachines", "Microsoft.Network/networkInterfaces",
		"properties.networkProfile.networkInterfaces", true),
	joinRule("Microsoft.Compute/virtualMachines", "Microsoft.Compute/disks",
		"properties.storageProfile.osDisk.managedDisk", false),
	joinRuleNested("Microsoft.Network/networkInterfaces", "Microsoft.Network/virtualNetworks/subnets",
		"properties.ipConfigurations", "properties.subnet.id"),
	joinRuleNested("Microsoft.Network/networkInterfaces", "Microsoft.Network/publicIPAddresses",
		"properties.ipConfigurations", "properties.publicIPAddress.id"),
	subnetToVnetRule,
	aksToVnetRule,
}

// findRelationshipRule looks up a rule by an unordered pair of canonical types.
// aIsFrom reports whether typeA matches the rule's own FromType (true) or ToType
// (false) — the caller uses this to know which variable to pass as fromVar.
func findRelationshipRule(typeA, typeB string) (rule relationshipRule, aIsFrom bool, ok bool) {
	for _, r := range relationshipTable {
		if r.FromType == typeA && r.ToType == typeB {
			return r, true, true
		}
		if r.FromType == typeB && r.ToType == typeA {
			return r, false, true
		}
	}
	return relationshipRule{}, false, false
}

// compileRelationship resolves both node kinds and compiles the join between
// them, in whichever direction the matching table entry expects.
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

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./pkg/compiler/kql/... -v`
Expected: PASS (all tests in this package so far)

- [ ] **Step 5: Commit**

```bash
git add pkg/compiler/kql/relationships.go pkg/compiler/kql/relationships_test.go pkg/compiler/kql/fakes_test.go
git commit -m "feat(kql): add the relationship table and join compilation"
```

---

## Task 3: WHERE and inline-property predicate compilation

**Files:**
- Create: `pkg/compiler/kql/where.go`
- Create: `pkg/compiler/kql/where_test.go`

**Interfaces:**
- Consumes: `kqlStringLiteral` (Task 1), `pkg/core`'s `KeyValuePair`, `Property`,
  `TemporalExpression` types (already exist, unmodified).
- Produces: `func compileKeyValuePair(kv *core.KeyValuePair) (string, error)`;
  `func compileInlineProperty(varName string, prop *core.Property) (string, error)`.

**Important — `KeyValuePair.Key` is already fully qualified.** The parser produces
`KeyValuePair{Key: "v.location", ...}` for `WHERE v.location = "eastus"` — the variable prefix is
already part of `Key`, so `compileKeyValuePair` uses `kv.Key` directly as the KQL path with no
extra prefixing. `Property.Key` (inline node properties, e.g. `{name: "foo"}`) is the opposite —
just `"name"`, unprefixed — so `compileInlineProperty` must prepend `varName + "."` itself. Do not
conflate these two cases; getting this backwards produces either a doubled prefix
(`v.v.location`) or a missing one (`name` instead of `v.name`).

- [ ] **Step 1: Write the failing tests**

Create `pkg/compiler/kql/where_test.go`:

```go
package kql

import (
	"testing"

	"github.com/TrimTechBr/cyphercloud/pkg/core"
)

func TestCompileKeyValuePair_Operators(t *testing.T) {
	cases := []struct {
		operator string
		want     string
	}{
		{"EQUALS", "v.location == 'eastus'"},
		{"NOT_EQUALS", "v.location != 'eastus'"},
		{"GREATER_THAN", "v.location > 'eastus'"},
		{"LESS_THAN", "v.location < 'eastus'"},
		{"GREATER_THAN_EQUALS", "v.location >= 'eastus'"},
		{"LESS_THAN_EQUALS", "v.location <= 'eastus'"},
		{"REGEX_COMPARE", "v.location matches regex 'eastus'"},
		{"CONTAINS", "v.location contains 'eastus'"},
	}
	for _, c := range cases {
		kv := &core.KeyValuePair{Key: "v.location", Value: "eastus", Operator: c.operator}
		got, err := compileKeyValuePair(kv)
		if err != nil {
			t.Fatalf("operator %s: unexpected error: %v", c.operator, err)
		}
		if got != c.want {
			t.Errorf("operator %s: got %q, want %q", c.operator, got, c.want)
		}
	}
}

func TestCompileKeyValuePair_Negated(t *testing.T) {
	kv := &core.KeyValuePair{Key: "v.location", Value: "eastus", Operator: "EQUALS", IsNegated: true}
	got, err := compileKeyValuePair(kv)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "not(v.location == 'eastus')"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileKeyValuePair_IntValue(t *testing.T) {
	kv := &core.KeyValuePair{Key: "d.sizeGB", Value: 128, Operator: "GREATER_THAN"}
	got, err := compileKeyValuePair(kv)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "d.sizeGB > 128"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileKeyValuePair_BoolValue(t *testing.T) {
	kv := &core.KeyValuePair{Key: "v.enabled", Value: true, Operator: "EQUALS"}
	got, err := compileKeyValuePair(kv)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "v.enabled == true"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileKeyValuePair_NilEquals(t *testing.T) {
	kv := &core.KeyValuePair{Key: "v.tags", Value: nil, Operator: "EQUALS"}
	got, err := compileKeyValuePair(kv)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "isnull(v.tags)"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileKeyValuePair_NilNotEquals(t *testing.T) {
	kv := &core.KeyValuePair{Key: "v.tags", Value: nil, Operator: "NOT_EQUALS"}
	got, err := compileKeyValuePair(kv)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "isnotnull(v.tags)"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileKeyValuePair_NilWithUnsupportedOperator(t *testing.T) {
	kv := &core.KeyValuePair{Key: "v.tags", Value: nil, Operator: "GREATER_THAN"}
	_, err := compileKeyValuePair(kv)
	if err == nil {
		t.Fatal("expected error for nil combined with GREATER_THAN, got nil")
	}
}

func TestCompileKeyValuePair_StringEscaping(t *testing.T) {
	kv := &core.KeyValuePair{Key: "v.name", Value: `O'Brien`, Operator: "EQUALS"}
	got, err := compileKeyValuePair(kv)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := `v.name == 'O\'Brien'`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileInlineProperty_PrependsVarName(t *testing.T) {
	prop := &core.Property{Key: "name", Value: "nginx"}
	got, err := compileInlineProperty("v", prop)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "v.name == 'nginx'"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileKeyValuePair_TemporalDatetimeLiteral(t *testing.T) {
	kv := &core.KeyValuePair{
		Key:      "v.createdAt",
		Operator: "GREATER_THAN",
		Value:    &core.TemporalExpression{Function: "datetime", Argument: "2026-01-01T00:00:00Z"},
	}
	got, err := compileKeyValuePair(kv)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "v.createdAt > datetime(2026-01-01T00:00:00Z)"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileKeyValuePair_TemporalAgoHours(t *testing.T) {
	kv := &core.KeyValuePair{
		Key:      "v.createdAt",
		Operator: "GREATER_THAN",
		Value: &core.TemporalExpression{
			Function:  "datetime",
			Operation: "-",
			RightExpr: &core.TemporalExpression{Function: "duration", Argument: "PT24H"},
		},
	}
	got, err := compileKeyValuePair(kv)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "v.createdAt > ago(24h)"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileKeyValuePair_TemporalAgoDays(t *testing.T) {
	kv := &core.KeyValuePair{
		Key:      "v.createdAt",
		Operator: "GREATER_THAN",
		Value: &core.TemporalExpression{
			Function:  "datetime",
			Operation: "-",
			RightExpr: &core.TemporalExpression{Function: "duration", Argument: "P7D"},
		},
	}
	got, err := compileKeyValuePair(kv)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "v.createdAt > ago(7d)"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileKeyValuePair_TemporalUnsupportedShape(t *testing.T) {
	kv := &core.KeyValuePair{
		Key:      "v.createdAt",
		Operator: "GREATER_THAN",
		Value: &core.TemporalExpression{
			Function:  "duration",
			Argument:  "PT1H",
			Operation: "+",
			RightExpr: &core.TemporalExpression{Function: "duration", Argument: "PT1H"},
		},
	}
	_, err := compileKeyValuePair(kv)
	if err == nil {
		t.Fatal("expected error for an unsupported temporal shape, got nil")
	}
}

func TestCompileKeyValuePair_UnsupportedValueType(t *testing.T) {
	kv := &core.KeyValuePair{Key: "v.x", Value: []string{"a"}, Operator: "EQUALS"}
	_, err := compileKeyValuePair(kv)
	if err == nil {
		t.Fatal("expected error for an unsupported value type, got nil")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./pkg/compiler/kql/... -run TestCompileKeyValuePair -v`
Expected: FAIL (build fails — `compileKeyValuePair` undefined)

- [ ] **Step 3: Implement `where.go`**

```go
package kql

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/TrimTechBr/cyphercloud/pkg/core"
)

var operatorSymbols = map[string]string{
	"EQUALS":              "==",
	"NOT_EQUALS":          "!=",
	"GREATER_THAN":        ">",
	"LESS_THAN":           "<",
	"GREATER_THAN_EQUALS": ">=",
	"LESS_THAN_EQUALS":    "<=",
	"REGEX_COMPARE":       "matches regex",
	"CONTAINS":            "contains",
}

// compileValue renders a non-nil KeyValuePair.Value/Property.Value as a KQL literal.
func compileValue(v interface{}) (string, error) {
	switch val := v.(type) {
	case string:
		return kqlStringLiteral(val), nil
	case int:
		return strconv.Itoa(val), nil
	case float64:
		return strconv.FormatFloat(val, 'g', -1, 64), nil
	case bool:
		if val {
			return "true", nil
		}
		return "false", nil
	case *core.TemporalExpression:
		return compileTemporalExpression(val)
	default:
		return "", fmt.Errorf("unsupported WHERE value type %T", v)
	}
}

// compilePredicate compiles a fully-qualified KQL predicate ("v.location ==
// 'eastus'") from a path that already includes its variable prefix.
func compilePredicate(path string, value interface{}, operator string, negated bool) (string, error) {
	if value == nil {
		switch operator {
		case "EQUALS":
			if negated {
				return fmt.Sprintf("isnotnull(%s)", path), nil
			}
			return fmt.Sprintf("isnull(%s)", path), nil
		case "NOT_EQUALS":
			if negated {
				return fmt.Sprintf("isnull(%s)", path), nil
			}
			return fmt.Sprintf("isnotnull(%s)", path), nil
		default:
			return "", fmt.Errorf("operator %q cannot be combined with a nil value", operator)
		}
	}
	symbol, ok := operatorSymbols[operator]
	if !ok {
		return "", fmt.Errorf("unsupported WHERE operator %q", operator)
	}
	valueLiteral, err := compileValue(value)
	if err != nil {
		return "", err
	}
	predicate := fmt.Sprintf("%s %s %s", path, symbol, valueLiteral)
	if negated {
		predicate = fmt.Sprintf("not(%s)", predicate)
	}
	return predicate, nil
}

// compileKeyValuePair compiles a WHERE condition. kv.Key is already fully
// qualified by the parser (e.g. "v.location") — used as-is, no prefixing.
func compileKeyValuePair(kv *core.KeyValuePair) (string, error) {
	return compilePredicate(kv.Key, kv.Value, kv.Operator, kv.IsNegated)
}

// compileInlineProperty compiles one inline node-pattern property ({key: val})
// as an implicit equality condition. Unlike KeyValuePair.Key, Property.Key is
// NOT prefixed by the parser, so varName is prepended here.
func compileInlineProperty(varName string, prop *core.Property) (string, error) {
	path := fmt.Sprintf("%s.%s", varName, prop.Key)
	return compilePredicate(path, prop.Value, "EQUALS", false)
}

// compileTemporalExpression renders a datetime()/duration() AST node as a KQL
// datetime literal or an ago()-style relative expression. Only two shapes are
// supported: a bare datetime("...") literal, and datetime() - duration("...")
// ("N units ago"), each with a single-unit ISO-8601 duration (hours or days).
func compileTemporalExpression(t *core.TemporalExpression) (string, error) {
	if t.Function == "datetime" && t.Operation == "" && t.RightExpr == nil {
		return fmt.Sprintf("datetime(%s)", t.Argument), nil
	}
	if t.Function == "datetime" && t.Operation == "-" && t.RightExpr != nil && t.RightExpr.Function == "duration" {
		timespan, err := iso8601DurationToKQLTimespan(t.RightExpr.Argument)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("ago(%s)", timespan), nil
	}
	return "", fmt.Errorf("unsupported temporal expression shape (function=%q operation=%q)", t.Function, t.Operation)
}

// iso8601DurationToKQLTimespan converts a single-unit ISO-8601 duration
// ("PT24H" or "P7D") into a KQL timespan literal ("24h" or "7d"). Combined
// durations (e.g. "P1DT12H") and other units are a compile error.
func iso8601DurationToKQLTimespan(iso string) (string, error) {
	if strings.HasPrefix(iso, "PT") && strings.HasSuffix(iso, "H") {
		hours := strings.TrimSuffix(strings.TrimPrefix(iso, "PT"), "H")
		if _, err := strconv.Atoi(hours); err != nil {
			return "", fmt.Errorf("invalid duration %q: %w", iso, err)
		}
		return hours + "h", nil
	}
	if strings.HasPrefix(iso, "P") && !strings.HasPrefix(iso, "PT") && strings.HasSuffix(iso, "D") {
		days := strings.TrimSuffix(strings.TrimPrefix(iso, "P"), "D")
		if _, err := strconv.Atoi(days); err != nil {
			return "", fmt.Errorf("invalid duration %q: %w", iso, err)
		}
		return days + "d", nil
	}
	return "", fmt.Errorf("unsupported duration format %q — only PT<n>H (hours) and P<n>D (days) are supported", iso)
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./pkg/compiler/kql/... -v`
Expected: PASS (all tests in this package so far)

- [ ] **Step 5: Commit**

```bash
git add pkg/compiler/kql/where.go pkg/compiler/kql/where_test.go
git commit -m "feat(kql): add WHERE and inline-property predicate compilation"
```

---

## Task 4: RETURN compilation

**Files:**
- Create: `pkg/compiler/kql/return.go`
- Create: `pkg/compiler/kql/return_test.go`

**Interfaces:**
- Consumes: `pkg/core`'s `ReturnClause`, `ReturnItem`, `OrderByItem` types (already exist,
  unmodified).
- Produces: `func compileReturnClause(rc *core.ReturnClause) (string, error)`.

- [ ] **Step 1: Write the failing tests**

Create `pkg/compiler/kql/return_test.go`:

```go
package kql

import (
	"testing"

	"github.com/TrimTechBr/cyphercloud/pkg/core"
)

func intPtr(i int) *int { return &i }

func TestCompileReturnClause_PlainProjectionDefaultAlias(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}}
	got, err := compileReturnClause(rc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "project v_name = v.name"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileReturnClause_PlainProjectionWithAlias(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name", Alias: "vmName"}}}
	got, err := compileReturnClause(rc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "project vmName = v.name"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileReturnClause_MultipleItems(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{
		{JsonPath: "v.name"},
		{JsonPath: "n.name"},
	}}
	got, err := compileReturnClause(rc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "project v_name = v.name, n_name = n.name"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileReturnClause_Count(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v", Aggregate: "COUNT"}}}
	got, err := compileReturnClause(rc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "summarize count = count()"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileReturnClause_CountWithAlias(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v", Aggregate: "COUNT", Alias: "total"}}}
	got, err := compileReturnClause(rc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "summarize total = count()"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileReturnClause_Sum(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "d.sizeGB", Aggregate: "SUM", Alias: "totalGB"}}}
	got, err := compileReturnClause(rc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "summarize totalGB = sum(d.sizeGB)"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileReturnClause_OrderBy(t *testing.T) {
	rc := &core.ReturnClause{
		Items:   []*core.ReturnItem{{JsonPath: "v.name"}},
		OrderBy: []*core.OrderByItem{{Field: "v.name", Direction: "DESC"}},
	}
	got, err := compileReturnClause(rc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "project v_name = v.name | order by v.name desc"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileReturnClause_Limit(t *testing.T) {
	rc := &core.ReturnClause{
		Items: []*core.ReturnItem{{JsonPath: "v.name"}},
		Limit: intPtr(10),
	}
	got, err := compileReturnClause(rc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "project v_name = v.name | take 10"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileReturnClause_SkipAndLimit(t *testing.T) {
	rc := &core.ReturnClause{
		Items: []*core.ReturnItem{{JsonPath: "v.name"}},
		Skip:  intPtr(20),
		Limit: intPtr(10),
	}
	got, err := compileReturnClause(rc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "project v_name = v.name | serialize | extend __rn = row_number() | where __rn > 20 | take 10"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileReturnClause_MixedPlainAndAggregateIsError(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{
		{JsonPath: "v", Aggregate: "COUNT"},
		{JsonPath: "v.name"},
	}}
	_, err := compileReturnClause(rc)
	if err == nil {
		t.Fatal("expected error for mixed plain and aggregate items, got nil")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./pkg/compiler/kql/... -run TestCompileReturnClause -v`
Expected: FAIL (build fails — `compileReturnClause` undefined)

- [ ] **Step 3: Implement `return.go`**

```go
package kql

import (
	"fmt"
	"strings"

	"github.com/TrimTechBr/cyphercloud/pkg/core"
)

var returnAliasSanitizer = strings.NewReplacer(".", "_", "[", "_", "]", "_")

// compileReturnClause compiles a RETURN clause into the trailing KQL pipeline:
// projection or aggregation, then order by, skip, and limit, in that order.
func compileReturnClause(rc *core.ReturnClause) (string, error) {
	var stages []string

	hasAggregate := false
	for _, item := range rc.Items {
		if item.Aggregate != "" {
			hasAggregate = true
			break
		}
	}

	if hasAggregate {
		var parts []string
		for _, item := range rc.Items {
			switch item.Aggregate {
			case "COUNT":
				alias := item.Alias
				if alias == "" {
					alias = "count"
				}
				parts = append(parts, fmt.Sprintf("%s = count()", alias))
			case "SUM":
				alias := item.Alias
				if alias == "" {
					alias = "sum"
				}
				parts = append(parts, fmt.Sprintf("%s = sum(%s)", alias, item.JsonPath))
			default:
				return "", fmt.Errorf("RETURN item %q has no aggregate but appears alongside an aggregated item — mixing plain and aggregated RETURN items is not supported", item.JsonPath)
			}
		}
		stages = append(stages, "summarize "+strings.Join(parts, ", "))
	} else {
		var parts []string
		for _, item := range rc.Items {
			alias := item.Alias
			if alias == "" {
				alias = returnAliasSanitizer.Replace(item.JsonPath)
			}
			parts = append(parts, fmt.Sprintf("%s = %s", alias, item.JsonPath))
		}
		stages = append(stages, "project "+strings.Join(parts, ", "))
	}

	if len(rc.OrderBy) > 0 {
		var parts []string
		for _, ob := range rc.OrderBy {
			dir := "asc"
			if strings.EqualFold(ob.Direction, "DESC") {
				dir = "desc"
			}
			parts = append(parts, fmt.Sprintf("%s %s", ob.Field, dir))
		}
		stages = append(stages, "order by "+strings.Join(parts, ", "))
	}

	if rc.Skip != nil {
		stages = append(stages, "serialize", "extend __rn = row_number()", fmt.Sprintf("where __rn > %d", *rc.Skip))
	}

	if rc.Limit != nil {
		stages = append(stages, fmt.Sprintf("take %d", *rc.Limit))
	}

	return strings.Join(stages, " | "), nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./pkg/compiler/kql/... -v`
Expected: PASS (all tests in this package so far)

- [ ] **Step 5: Commit**

```bash
git add pkg/compiler/kql/return.go pkg/compiler/kql/return_test.go
git commit -m "feat(kql): add RETURN compilation"
```

---

## Task 5: `Compile` — top-level dispatch and integration

**Files:**
- Create: `pkg/compiler/kql/compiler.go`
- Create: `pkg/compiler/kql/compiler_test.go`

**Interfaces:**
- Consumes: everything from Tasks 1-4 (`compileNodeStage`, `compileRelationship`,
  `compileKeyValuePair`, `compileInlineProperty`, `compileReturnClause`), plus `pkg/core`'s
  `Expression`, `Clause`, `MatchClause`, `Filter`, `CreateClause`, `SetClause`, `DeleteClause`,
  `ReturnClause` types and `pkg/provider`'s `Scope`, `CompiledQuery` types (all already exist,
  unmodified).
- Produces: `func Compile(ctx context.Context, ast *core.Expression, scope provider.Scope, resolver ResourceTypeResolver) (provider.CompiledQuery, error)`
  — this is the package's public entry point and the deliverable of this whole plan.

- [ ] **Step 1: Write the failing tests**

Create `pkg/compiler/kql/compiler_test.go`:

```go
package kql

import (
	"context"
	"testing"

	"github.com/TrimTechBr/cyphercloud/pkg/core"
	"github.com/TrimTechBr/cyphercloud/pkg/provider"
)

func TestCompile_SingleNodeWithWhereAndReturn(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{
			Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}},
			ExtraFilters: []*core.Filter{
				{Type: "KeyValuePair", KeyValuePair: &core.KeyValuePair{Key: "v.location", Value: "eastus", Operator: "EQUALS"}},
			},
		},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}},
	}}
	scope := provider.Scope{Contexts: []string{"sub-1"}}
	resolver := &fakeResolver{types: map[string]string{"vm": "Microsoft.Compute/virtualMachines"}}

	got, err := Compile(context.Background(), ast, scope, resolver)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Resources | where type =~ 'Microsoft.Compute/virtualMachines' | project v = pack_all() | where v.location == 'eastus' | project v_name = v.name"
	if got.Raw != want {
		t.Errorf("Raw got  %q\nRaw want %q", got.Raw, want)
	}
	if got.Scope.Contexts[0] != "sub-1" {
		t.Errorf("Scope not passed through: got %+v", got.Scope)
	}
}

func TestCompile_KindlessNode(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "x"}, IsAnonymous: false}}},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "x.name"}}},
	}}
	got, err := Compile(context.Background(), ast, provider.Scope{}, &fakeResolver{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Resources | project x = pack_all() | project x_name = x.name"
	if got.Raw != want {
		t.Errorf("got %q, want %q", got.Raw, want)
	}
}

func TestCompile_RelationshipPattern(t *testing.T) {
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
	got, err := Compile(context.Background(), ast, provider.Scope{}, resolver)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Resources | where type =~ 'Microsoft.Compute/virtualMachines' | project v = pack_all() | mv-expand ref = v.properties.networkProfile.networkInterfaces | extend __fromKey = tostring(ref.id) | join kind=inner (Resources | where type =~ 'Microsoft.Network/networkInterfaces' | project n = pack_all() | extend __toKey = tostring(n.id)) on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey, ref | project v_name = v.name, n_name = n.name"
	if got.Raw != want {
		t.Errorf("Raw got  %q\nRaw want %q", got.Raw, want)
	}
}

func TestCompile_InlineNodeProperty(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{
			Name: "v", Kind: "vm",
			Properties: &core.Properties{PropertyList: []*core.Property{{Key: "name", Value: "web-01"}}},
		}}}},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}},
	}}
	resolver := &fakeResolver{types: map[string]string{"vm": "Microsoft.Compute/virtualMachines"}}
	got, err := Compile(context.Background(), ast, provider.Scope{}, resolver)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Resources | where type =~ 'Microsoft.Compute/virtualMachines' | project v = pack_all() | where v.name == 'web-01' | project v_name = v.name"
	if got.Raw != want {
		t.Errorf("got %q, want %q", got.Raw, want)
	}
}

func TestCompile_RejectsCreateClause(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{&core.CreateClause{}}}
	_, err := Compile(context.Background(), ast, provider.Scope{}, &fakeResolver{})
	if err == nil {
		t.Fatal("expected error for CREATE, got nil")
	}
}

func TestCompile_RejectsSetClause(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
		&core.SetClause{},
	}}
	_, err := Compile(context.Background(), ast, provider.Scope{}, &fakeResolver{})
	if err == nil {
		t.Fatal("expected error for SET, got nil")
	}
}

func TestCompile_RejectsDeleteClause(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
		&core.DeleteClause{NodeIds: []string{"v"}},
	}}
	_, err := Compile(context.Background(), ast, provider.Scope{}, &fakeResolver{})
	if err == nil {
		t.Fatal("expected error for DELETE, got nil")
	}
}

func TestCompile_RejectsMissingReturnClause(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
	}}
	_, err := Compile(context.Background(), ast, provider.Scope{}, &fakeResolver{})
	if err == nil {
		t.Fatal("expected error for a MATCH with no RETURN, got nil")
	}
}

func TestCompile_RejectsTooManyNodesWithNoRelationship(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{
			{ResourceProperties: &core.ResourceProperties{Name: "a", Kind: "vm"}},
			{ResourceProperties: &core.ResourceProperties{Name: "b", Kind: "disk"}},
		}},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "a.name"}}},
	}}
	_, err := Compile(context.Background(), ast, provider.Scope{}, &fakeResolver{})
	if err == nil {
		t.Fatal("expected error for two unrelated nodes, got nil")
	}
}

func TestCompile_RejectsSubMatchFilter(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{
			Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}},
			ExtraFilters: []*core.Filter{{Type: "SubMatch", SubMatch: &core.SubMatch{ReferenceNodeName: "v"}}},
		},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}},
	}}
	resolver := &fakeResolver{types: map[string]string{"vm": "Microsoft.Compute/virtualMachines"}}
	_, err := Compile(context.Background(), ast, provider.Scope{}, resolver)
	if err == nil {
		t.Fatal("expected error for a SubMatch filter, got nil")
	}
}

func TestCompile_UnknownRelationshipPairPropagatesError(t *testing.T) {
	aNode := &core.NodePattern{ResourceProperties: &core.ResourceProperties{Name: "a", Kind: "vm"}}
	bNode := &core.NodePattern{ResourceProperties: &core.ResourceProperties{Name: "b", Kind: "aks"}}
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{
			Nodes:         []*core.NodePattern{aNode, bNode},
			Relationships: []*core.Relationship{{Direction: core.Right, LeftNode: aNode, RightNode: bNode}},
		},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "a.name"}}},
	}}
	resolver := &fakeResolver{types: map[string]string{
		"vm":  "Microsoft.Compute/virtualMachines",
		"aks": "Microsoft.ContainerService/managedClusters",
	}}
	_, err := Compile(context.Background(), ast, provider.Scope{}, resolver)
	if err == nil {
		t.Fatal("expected error for an unmapped relationship pair, got nil")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./pkg/compiler/kql/... -run TestCompile_ -v`
Expected: FAIL (build fails — `Compile` undefined)

- [ ] **Step 3: Implement `compiler.go`**

```go
package kql

import (
	"context"
	"fmt"
	"strings"

	"github.com/TrimTechBr/cyphercloud/pkg/core"
	"github.com/TrimTechBr/cyphercloud/pkg/provider"
)

// Compile walks a parsed Cypher-like AST and produces the KQL query text a
// NativeGraphQuerier (e.g. the Azure provider) can execute. scope is passed
// through unchanged — Compile makes no decisions about which subscriptions a
// query runs against.
func Compile(ctx context.Context, ast *core.Expression, scope provider.Scope, resolver ResourceTypeResolver) (provider.CompiledQuery, error) {
	var matchClause *core.MatchClause
	var returnClause *core.ReturnClause

	for _, clause := range ast.Clauses {
		switch c := clause.(type) {
		case *core.MatchClause:
			if matchClause != nil {
				return provider.CompiledQuery{}, fmt.Errorf("unsupported query shape: multiple MATCH clauses")
			}
			matchClause = c
		case *core.ReturnClause:
			if returnClause != nil {
				return provider.CompiledQuery{}, fmt.Errorf("unsupported query shape: multiple RETURN clauses")
			}
			returnClause = c
		case *core.CreateClause:
			return provider.CompiledQuery{}, fmt.Errorf("CypherCloud is read-only: CREATE is not supported")
		case *core.SetClause:
			return provider.CompiledQuery{}, fmt.Errorf("CypherCloud is read-only: SET is not supported")
		case *core.DeleteClause:
			return provider.CompiledQuery{}, fmt.Errorf("CypherCloud is read-only: DELETE is not supported")
		default:
			return provider.CompiledQuery{}, fmt.Errorf("unsupported clause type %T", clause)
		}
	}

	if matchClause == nil || returnClause == nil {
		return provider.CompiledQuery{}, fmt.Errorf("unsupported query shape: a compilable query needs exactly one MATCH and one RETURN clause")
	}

	matchStage, err := compileMatchClause(ctx, matchClause, resolver)
	if err != nil {
		return provider.CompiledQuery{}, err
	}

	returnStage, err := compileReturnClause(returnClause)
	if err != nil {
		return provider.CompiledQuery{}, err
	}

	raw := matchStage
	if returnStage != "" {
		raw = raw + " | " + returnStage
	}

	return provider.CompiledQuery{Raw: raw, Scope: scope}, nil
}

// compileMatchClause compiles the MATCH clause's node/relationship pattern,
// its inline node properties, and its ExtraFilters (WHERE) into the leading
// KQL pipeline text (everything before RETURN's stage).
func compileMatchClause(ctx context.Context, mc *core.MatchClause, resolver ResourceTypeResolver) (string, error) {
	var baseStage string

	switch {
	case len(mc.Nodes) == 1 && len(mc.Relationships) == 0:
		node := mc.Nodes[0]
		stage, err := compileNodeStage(ctx, node.ResourceProperties.Name, node.ResourceProperties.Kind, resolver)
		if err != nil {
			return "", err
		}
		baseStage = stage
	case len(mc.Nodes) == 2 && len(mc.Relationships) == 1:
		rel := mc.Relationships[0]
		left := rel.LeftNode.ResourceProperties
		right := rel.RightNode.ResourceProperties
		stage, err := compileRelationship(ctx, left.Name, left.Kind, right.Name, right.Kind, resolver)
		if err != nil {
			return "", err
		}
		baseStage = stage
	default:
		return "", fmt.Errorf("unsupported query shape: MATCH must have exactly one node with no relationships, or exactly two nodes joined by exactly one relationship (got %d nodes, %d relationships)", len(mc.Nodes), len(mc.Relationships))
	}

	var filterStages []string
	for _, node := range mc.Nodes {
		if node.ResourceProperties.Properties == nil {
			continue
		}
		for _, prop := range node.ResourceProperties.Properties.PropertyList {
			predicate, err := compileInlineProperty(node.ResourceProperties.Name, prop)
			if err != nil {
				return "", err
			}
			filterStages = append(filterStages, "where "+predicate)
		}
	}

	for _, filter := range mc.ExtraFilters {
		switch filter.Type {
		case "KeyValuePair":
			predicate, err := compileKeyValuePair(filter.KeyValuePair)
			if err != nil {
				return "", err
			}
			filterStages = append(filterStages, "where "+predicate)
		case "SubMatch":
			return "", fmt.Errorf("nested relationship patterns in WHERE (SubMatch) are not yet supported")
		default:
			return "", fmt.Errorf("unknown filter type %q", filter.Type)
		}
	}

	stages := append([]string{baseStage}, filterStages...)
	return strings.Join(stages, " | "), nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./pkg/compiler/kql/... -v`
Expected: PASS (every test in the package, including all of Tasks 1-4's)

- [ ] **Step 5: Commit**

```bash
git add pkg/compiler/kql/compiler.go pkg/compiler/kql/compiler_test.go
git commit -m "feat(kql): add Compile top-level dispatch and integration tests"
```

---

## Task 6: Final verification and manual validation against the real subscription

**Files:** none created or modified — this task is verification only.

**Interfaces:**
- Consumes: everything produced by Tasks 1-5.
- Produces: nothing new; confirms the package as a whole is correct, and that a sample of its
  output actually executes against real Azure Resource Graph.

- [ ] **Step 1: Full package test run**

Run:
```bash
export PATH="/c/Program Files/Go/bin:$PATH"
go test ./pkg/compiler/kql/... -v
```
Expected: PASS, every test from Tasks 1-5.

- [ ] **Step 2: Whole-repository build and test**

Run:
```bash
export PATH="/c/Program Files/Go/bin:$PATH"
go build ./...
go test ./...
```
Expected: both succeed with zero errors — `pkg/compiler/kql` is purely additive, so nothing
outside it should change behavior.

- [ ] **Step 3: Vet and format check**

Run:
```bash
export PATH="/c/Program Files/Go/bin:$PATH"
go vet ./pkg/compiler/kql/...
gofmt -l pkg/compiler/kql
```
Expected: `go vet` prints nothing. `gofmt -l` prints nothing — if it lists a file, run
`gofmt -w` on it and re-check.

- [ ] **Step 4: Manual validation against the real Azure subscription**

This exercises the one thing unit tests structurally cannot: whether the generated KQL is not
just plausible-looking but actually accepted by Azure Resource Graph's real parser. It is not
part of `go test` and CI does not depend on it — it depends on the ambient `az login` session
already active in this environment (confirmed working in the Azure provider sub-project:
subscription `5112feb7-2329-4221-99d5-a699a4a907cb`).

Write a throwaway program (not committed) that constructs a few representative ASTs by hand,
compiles each with `kql.Compile`, and executes the result through the already-built Azure
provider's `NativeQuery`:

```bash
export PATH="/c/Program Files/Go/bin:$PATH"
mkdir -p /tmp/kql-manual-check
cat > /tmp/kql-manual-check/main.go <<'EOF'
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/TrimTechBr/cyphercloud/pkg/compiler/kql"
	"github.com/TrimTechBr/cyphercloud/pkg/core"
	"github.com/TrimTechBr/cyphercloud/pkg/provider"
	azureprovider "github.com/TrimTechBr/cyphercloud/pkg/provider/azure"
)

func run(ctx context.Context, name string, p *azureprovider.Provider, scope provider.Scope, ast *core.Expression) {
	compiled, err := kql.Compile(ctx, ast, scope, p)
	if err != nil {
		log.Fatalf("[%s] compile failed: %v", name, err)
	}
	fmt.Printf("[%s] KQL: %s\n", name, compiled.Raw)
	result, err := p.NativeQuery(ctx, compiled)
	if err != nil {
		log.Fatalf("[%s] NativeQuery failed: %v", name, err)
	}
	fmt.Printf("[%s] returned %d row(s)\n", name, len(result.Rows))
}

func main() {
	ctx := context.Background()
	p, err := azureprovider.New()
	if err != nil {
		log.Fatalf("New() failed: %v", err)
	}
	scopes, err := p.ListScopes(ctx)
	if err != nil {
		log.Fatalf("ListScopes failed: %v", err)
	}
	if len(scopes) == 0 {
		log.Fatal("no accessible subscriptions found")
	}
	scope := provider.Scope{Contexts: []string{scopes[0].ID}}

	// 1. Simple kinded MATCH + WHERE + RETURN with LIMIT.
	run(ctx, "simple", p, scope, &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
		&core.ReturnClause{
			Items: []*core.ReturnItem{{JsonPath: "v.name"}, {JsonPath: "v.location"}},
			Limit: func() *int { n := 5; return &n }(),
		},
	}})

	// 2. Aggregation: count all storage accounts.
	run(ctx, "count", p, scope, &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "s", Kind: "storage"}}}},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "s", Aggregate: "COUNT", Alias: "total"}}},
	}})

	// 3. SKIP + LIMIT.
	run(ctx, "skip-limit", p, scope, &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
		&core.ReturnClause{
			Items: []*core.ReturnItem{{JsonPath: "v.name"}},
			Skip:  func() *int { n := 0; return &n }(),
			Limit: func() *int { n := 5; return &n }(),
		},
	}})

	fmt.Println("all manual checks passed")
}
EOF
go run /tmp/kql-manual-check/main.go
rm -rf /tmp/kql-manual-check
```

Note: the relationship-join case (e.g. `vm→nic`) is deliberately not included in this baseline
script unless the subscription is known to contain at least one VM with an attached NIC — if you
have such a resource available, add a fourth `run(...)` call compiling a `vm`-`nic` relationship
pattern (mirroring `TestCompile_RelationshipPattern`'s AST shape) and confirm it also returns
without a KQL syntax error; if not, note in the report that the join templates were only verified
by unit test, not against live data, and flag this as a residual risk for the CLI-wiring
sub-project to close out with a real resource present.

Expected: each `run(...)` call prints its compiled KQL and a row count with no fatal error. If any
step fails, do not silently work around it — report the exact KQL text and the exact Azure error.
A failure here almost always means one of the join/predicate templates has a real KQL syntax
mistake (the class of bug this step exists to catch) — do not modify `pkg/provider/azure` to work
around it; the fix belongs in `pkg/compiler/kql`.

- [ ] **Step 5: Report**

Report the output of Step 4 (compiled KQL + row counts for each case, and whether the relationship
case was exercised) in the task report — this is the evidence the design's "manual validation"
requirement is satisfied.

No commit for this task — nothing changed. Report PASS/FAIL for each step above.
