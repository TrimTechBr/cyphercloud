# Remove Kubernetes Provider Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Delete every Kubernetes-specific piece the new `Provider` interface (from the previous
sub-project) obsoletes, and get `go build ./...` passing cleanly across the whole repository
again.

**Architecture:** Mostly subtractive: delete `operator/`, `pkg/provider/apiserver/`, and
`pkg/core`'s Kubernetes-shaped Tier 1 execution engine (JSONPath matching, GVR discovery
caching, per-context fan-out). Rewrite `pkg/core/engine.go` to a minimal stub that compiles
against the new `Provider` interface and errors clearly on `Execute`. Adjust `cmd/` callers:
delete handlers/functions with zero equivalent outside Kubernetes (kubeconfig reading, namespace
listing, GVR-based autocomplete), and replace provider-construction call sites with a shared stub
that returns a clear "not configured yet" error.

**Tech Stack:** Go 1.24 (existing module). No new dependencies.

## Global Constraints

- Module path is `github.com/avitaltamir/cyphernetes` — unchanged.
- No mutation capability anywhere (already true from the previous sub-project; this plan removes
  the last mutation-execution code, `pkg/core/set.go`).
- `pkg/core/parser.go` and `pkg/core/types.go` are NOT touched — the CREATE/SET/DELETE clause
  *grammar* stays defined but unexecuted, per the previous sub-project's decision. Only clause
  *execution* and Kubernetes-specific read-path code are removed in this plan.
- Acceptance bar for the whole plan: `go build ./...` succeeds with zero errors across the
  entire repository, and `go test ./...` passes for everything that remains after deletion.
- `operator/` has its own `go.mod` — it is a fully separate Go module. Deleting it does not
  touch the root module's `go.mod`/`go.sum`.

## File Structure

**Deleted entirely:** `operator/` (whole directory, separate module), `pkg/provider/apiserver/`,
`pkg/core/get.go`, `relationship.go`, `relationship_match.go`, `relationship_types.go`,
`kind_resolution.go`, `cache.go`, `set.go`, `dryrun_test.go`, `execute.go`, `multicontext.go`, `e2e/` (whole
directory), `execution_hardening_test.go`, `execution_paths_test.go`, `helper_hardening_test.go`,
`kind_resolution_test.go`, `relationship_test.go`, `cmd/cyphernetes/operator.go`,
`operator_test.go`, `autocomplete.go`, `autocomplete_test.go`.

**Rewritten:** `pkg/core/engine.go` (stub), `cmd/cyphernetes/api.go` (remove
handleGetContext/handleGetNamespaces/handleSetNamespace/handleAutocomplete and their routes,
fix handleQuery/handleConvertResourceName), `cmd/cyphernetes/shell.go` (stub provider
construction, stub `getCurrentContextFromConfig`, replace `CyphernetesCompleter` with a no-op),
`cmd/cyphernetes/query.go`, `cmd/cyphernetes/web.go`, `cmd/kubectl-cypher/main.go` (stub provider
construction, drop `WithDryRun` from `Execute` calls), `pkg/core/query_test.go` (remove the one
test depending on deleted kind-resolution code).

**Created:** a tiny shared provider-construction stub in each of the two `main` packages
(`cmd/cyphernetes` and `cmd/kubectl-cypher`, which cannot share code without a new importable
package — not worth introducing for four lines).

---

### Task 1: Delete the operator

**Files:**
- Delete: `operator/` (entire directory — separate Go module)
- Delete: `cmd/cyphernetes/operator.go`
- Delete: `cmd/cyphernetes/operator_test.go`

**Interfaces:**
- Consumes: nothing.
- Produces: nothing — `operatorCmd` (the `cyphernetes operator` subcommand) no longer exists.
  Verified: `operatorCmd` is declared and registered (`rootCmd.AddCommand(operatorCmd)`) only
  within `operator.go` itself — no other file references it.

- [ ] **Step 1: Delete the files**

```bash
rm -rf operator/
rm cmd/cyphernetes/operator.go cmd/cyphernetes/operator_test.go
```

- [ ] **Step 2: Verify the root module still resolves (operator/ was a separate module, this should be a no-op check)**

Run: `go list -m all` (from repo root)
Expected: no error, and the output does not mention any `operator`-scoped replace directive
(there shouldn't be one — `operator/` was never part of the root module).

- [ ] **Step 3: Commit**

```bash
git add -A -- operator/ cmd/cyphernetes/operator.go cmd/cyphernetes/operator_test.go
git commit -m "chore: remove Kubernetes operator

The operator (CRD, controller-runtime reconciler, Helm chart) is
Kubernetes-native with no equivalent for a cloud-agnostic tool. Its own
go.mod means this doesn't touch the root module."
```

---

### Task 2: Delete the Kubernetes provider implementation

**Files:**
- Delete: `pkg/provider/apiserver/` (entire directory: `provider.go`, `provider_test.go`)

**Interfaces:**
- Consumes: nothing.
- Produces: nothing — `apiserver.APIServerProvider`, `apiserver.APIServerProviderConfig`,
  `apiserver.NewAPIServerProviderWithOptions` no longer exist. Every caller of these (in
  `cmd/cyphernetes/*.go` and `cmd/kubectl-cypher/main.go`) is fixed in Tasks 6–8 of this plan —
  do not fix them in this task. It is expected and fine for `go build ./cmd/...` to fail with
  "package not found" errors after this task, until those later tasks land.

- [ ] **Step 1: Delete the directory**

```bash
rm -rf pkg/provider/apiserver/
```

- [ ] **Step 2: Confirm the deletion is exactly what's expected**

Run: `go build ./pkg/...`
Expected: `pkg/provider` and `pkg/provider/fake` build clean (unchanged from before); no
`pkg/provider/apiserver` package exists to report on at all (not even a failure — it's gone).

- [ ] **Step 3: Commit**

```bash
git add -A -- pkg/provider/apiserver/
git commit -m "chore: remove Kubernetes provider implementation

Superseded by the generic Provider interface. A Kubernetes
implementation is not part of this project's goals. Callers in cmd/
are fixed in later tasks of this plan."
```

---

### Task 3: Rewrite engine.go to a stub; delete the obsolete multi-context executor

**Files:**
- Modify: `pkg/core/engine.go` (full rewrite)
- Delete: `pkg/core/multicontext.go`

**Interfaces:**
- Consumes: `provider.Provider` from `github.com/avitaltamir/cyphernetes/pkg/provider` (already
  the new interface from the previous sub-project — `ResolveResourceType(ctx, kind)`,
  `ListResources(ctx, resourceType, scope)`, `ListScopes(ctx)`; `NativeGraphQuerier` optional
  capability).
- Produces: `Node{Id, Kind, Name, Namespace string}`, `Edge{From, To, Type string}`,
  `Graph{Nodes []Node; Edges []Edge}`, `QueryResult{Data map[string]interface{}; Graph Graph}`,
  `QueryExecutor` (holds a `provider.Provider`), `NewQueryExecutor(p provider.Provider) (*QueryExecutor, error)`,
  `GetQueryExecutorInstance(p provider.Provider) *QueryExecutor`,
  `(*QueryExecutor) Execute(ast *Expression, namespace string) (QueryResult, error)` — note the
  signature drops `opts ...ExecuteOption` entirely: grepping the whole `cmd/` tree, the only
  constructor of an `ExecuteOption` was `WithDryRun`, which no longer exists (no mutation), so no
  variadic parameter is needed at all. Later tasks (6–8) update every `Execute(...)` call site to
  match this two-argument signature. `(*QueryExecutor) Provider() provider.Provider` (unchanged).

- [ ] **Step 1: Replace engine.go's contents**

```go
// pkg/core/engine.go
package core

import (
	"fmt"
	"sync"

	"github.com/avitaltamir/cyphernetes/pkg/provider"
)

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

type QueryExecutor struct {
	provider provider.Provider
}

var (
	executorInstance *QueryExecutor
	once             sync.Once
	Namespace        string
	// KubeContext is the kubeconfig context to use. When empty, the kubeconfig's
	// current-context is used. Set via the global --context CLI flag.
	//
	// This is vestigial: it has no effect until CLI wiring (a later sub-project)
	// replaces it with cloud-native scope selection.
	KubeContext   string
	LogLevel      string
	OutputFormat  string
	AllNamespaces bool
	CleanOutput   bool
	NoColor       bool
)

func NewQueryExecutor(p provider.Provider) (*QueryExecutor, error) {
	if p == nil {
		return nil, fmt.Errorf("provider cannot be nil")
	}

	return &QueryExecutor{
		provider: p,
	}, nil
}

// Execute is a stub. The real query execution engine (compiling the AST to a
// cloud-native query and calling the provider's NativeGraphQuerier) lands in a
// later sub-project.
func (q *QueryExecutor) Execute(ast *Expression, namespace string) (QueryResult, error) {
	return QueryResult{}, fmt.Errorf("query execution not yet implemented — the Azure provider and query compiler land in a later sub-project")
}

func GetQueryExecutorInstance(p provider.Provider) *QueryExecutor {
	once.Do(func() {
		if p == nil {
			fmt.Println("Error creating query executor: executor error")
			return
		}

		executor, err := NewQueryExecutor(p)
		if err != nil {
			fmt.Printf("Error creating QueryExecutor instance: %v\n", err)
			return
		}

		executorInstance = executor
	})
	return executorInstance
}

func (q *QueryExecutor) Provider() provider.Provider {
	return q.provider
}
```

- [ ] **Step 2: Delete multicontext.go**

```bash
rm pkg/core/multicontext.go
```

This file's `ExecuteMultiContextQuery`/`GetContextQueryExecutor`/`prefixVariables` implemented a
per-Kubernetes-context fan-out-and-merge execution model. It cannot compile against the new
`Provider` interface (`CreateProviderForContext` no longer exists), and its model is superseded
by the previous sub-project's `Scope`/`ResolveScope` design: a query's `IN` clause now resolves
to one `provider.Scope{Contexts: [...]}` carried in a single `CompiledQuery`, not N separate
provider instances re-running the query.

- [ ] **Step 3: Verify pkg/core compiles in isolation (it won't fully build yet — the deleted files from Task 4 are still present and reference things engine.go no longer has)**

Run: `go build ./pkg/core/... 2>&1 | head -30`
Expected: errors from `get.go`, `relationship.go`, `relationship_match.go`,
`relationship_types.go`, `kind_resolution.go`, `cache.go`, `set.go` referencing symbols removed
from `engine.go` in this step (`GvrCache`, `ResourceSpecs`, `ExecuteOption`, `WithDryRun`,
`GetContextQueryExecutor`) or the deleted old `Provider` interface methods. This is expected —
Task 4 deletes those files next.

- [ ] **Step 4: Commit**

```bash
git add -A -- pkg/core/engine.go pkg/core/multicontext.go
git commit -m "refactor(core): reduce engine.go to a stub, remove multi-context executor

Execute() now returns a clear not-yet-implemented error instead of
running the Kubernetes-shaped JSONPath execution engine (deleted next).
multicontext.go's per-context fan-out model is superseded by the
Scope/ResolveScope design from the previous sub-project."
```

---

### Task 4: Delete the Tier 1 execution engine

**Files:**
- Delete: `pkg/core/get.go`, `relationship.go`, `relationship_match.go`, `relationship_types.go`,
  `kind_resolution.go`, `cache.go`, `set.go`, `dryrun_test.go`, `execute.go`

**Note:** `execute.go` was missed when this plan was first written — it is the orchestration
layer of the same Tier 1 engine (`ExecuteSingleQuery`, kindless-node rewriting, relationship
processing) and references only symbols defined in the other files in this list. Verified: the
only reference to `execute.go`'s exports (`ExecuteSingleQuery`) anywhere outside `execute.go`
itself is in `pkg/core/execution_paths_test.go`, which Task 5 already deletes. It must be
deleted here, in the same task as the files it's inseparable from — deleting the other 8 without
it leaves `go build ./pkg/core/` failing on `execute.go`'s undefined references.

**Interfaces:**
- Consumes: nothing (this task only deletes).
- Produces: nothing. Confirms `go build ./pkg/core/...` no longer references any symbol these
  files defined.

- [ ] **Step 1: Delete the files**

```bash
rm pkg/core/get.go pkg/core/relationship.go pkg/core/relationship_match.go \
   pkg/core/relationship_types.go pkg/core/kind_resolution.go pkg/core/cache.go \
   pkg/core/set.go pkg/core/dryrun_test.go pkg/core/execute.go
```

- [ ] **Step 2: Verify pkg/core's production code (non-test) compiles clean**

Run: `go build ./pkg/core/`
Expected: succeeds with no errors. (Test files are handled in Task 5 — `go build` does not
compile `_test.go` files, so this step isolates production-code correctness first.)

- [ ] **Step 3: Commit**

```bash
git add -A -- pkg/core/get.go pkg/core/relationship.go pkg/core/relationship_match.go \
   pkg/core/relationship_types.go pkg/core/kind_resolution.go pkg/core/cache.go \
   pkg/core/set.go pkg/core/dryrun_test.go pkg/core/execute.go
git commit -m "chore(core): remove the Kubernetes-shaped Tier 1 execution engine

get.go, relationship.go, relationship_match.go, relationship_types.go,
kind_resolution.go, cache.go, set.go, and execute.go (the orchestration
layer tying them together) implemented JSONPath-based resource matching
and GVR discovery caching built entirely around
Kubernetes conventions (ownerReferences, label selectors). No current
consumer: Azure uses the Tier 2 native query path exclusively. Reviving
a generic version of this is deferred to whenever a cloud without
native query support is actually in scope."
```

---

### Task 5: Delete obsolete tests

**Post-implementation note:** this section assumed `query_test.go` had content unrelated to
kind resolution worth keeping, and didn't anticipate `engine_test.go`. Neither assumption held.
Task 4 emptied `pkg/core/query.go` to just `package core`, and `query_test.go`'s entire content
(`MockRelationshipResolver` + `TestRewriteQueryForKindlessNodes`) tested only the deleted
`rewriteQueryForKindlessNodes` — nothing was left to keep, so the whole file was deleted rather
than trimmed. That, in turn, left `engine_test.go`'s `MockProvider` (a mock implementing the old
Kubernetes-shaped `Provider` interface) with zero remaining consumers and no longer
type-checking against the current interface — it was removed, keeping `engine_test.go`'s one
real test (`TestJsonPath`, unrelated to Kubernetes). Verified: both changes were necessary for
`go vet ./pkg/core/...` to pass, not scope creep.

**Files:**
- Delete: `pkg/core/e2e/` (entire directory)
- Delete: `pkg/core/execution_hardening_test.go`, `execution_paths_test.go`,
  `helper_hardening_test.go`, `kind_resolution_test.go`, `relationship_test.go`,
  `query_test.go` (deleted whole, not trimmed — see note above)
- Modify: `pkg/core/engine_test.go` (remove the dead `MockProvider`, keep `TestJsonPath`)

**Interfaces:**
- Consumes: nothing new.
- Produces: nothing new — `pkg/core`'s test suite compiles and passes.

- [ ] **Step 1: Delete the directory and whole-file test deletions**

```bash
rm -rf pkg/core/e2e/
rm pkg/core/execution_hardening_test.go pkg/core/execution_paths_test.go \
   pkg/core/helper_hardening_test.go pkg/core/kind_resolution_test.go \
   pkg/core/relationship_test.go
```

- [ ] **Step 2: Find and remove the kindless-node test in query_test.go**

Run: `grep -n "MockRelationshipResolver\|FindPotentialKindsIntersection\|mockFindPotentialKinds\|TestRewriteQueryForKindlessNodes" pkg/core/query_test.go`

This will show the `MockRelationshipResolver` type, its `FindPotentialKindsIntersection` method,
and the test function(s) that use `mockFindPotentialKinds` (a package var that no longer exists
— it was declared in the old `engine.go`, removed in Task 3). Read the matched line ranges with
your file-viewing tool, identify the full extent of the `MockRelationshipResolver` type
declaration and every test function that references it or `mockFindPotentialKinds`, and delete
exactly those — leave every other test function in the file untouched (`query_test.go` also
tests `IsKindless`/`RenderQueryLiteral`-style behavior that has no dependency on the deleted
kind-resolution code and must survive).

- [ ] **Step 3: Verify pkg/core's tests compile**

Run: `go vet ./pkg/core/...`
Expected: no errors. (`go vet` type-checks test files without requiring every test to pass yet —
use this as a fast compile-correctness check before running the full suite in Task 9.)

- [ ] **Step 4: Commit**

```bash
git add -A -- pkg/core/e2e/ pkg/core/execution_hardening_test.go \
   pkg/core/execution_paths_test.go pkg/core/helper_hardening_test.go \
   pkg/core/kind_resolution_test.go pkg/core/relationship_test.go pkg/core/query_test.go
git commit -m "chore(core): remove tests for the deleted Tier 1 execution engine

e2e/ and the hardening/kind-resolution/relationship test files
exercised only the deleted engine's internals. query_test.go keeps
every test unrelated to kind resolution."
```

---

### Task 6: Delete GVR-based autocomplete

**Files:**
- Delete: `cmd/cyphernetes/autocomplete.go`, `cmd/cyphernetes/autocomplete_test.go`
- Modify: `cmd/cyphernetes/shell.go` (replace the `CyphernetesCompleter` reference with a no-op)

**Interfaces:**
- Consumes: nothing.
- Produces: a `noopCompleter` type in `shell.go` implementing the `readline.AutoCompleter`
  interface (`Do(line []rune, pos int) ([][]rune, int)`) that the `github.com/wader/readline`
  library's `Config.AutoComplete` field expects — verified this is the only consumer of
  `CyphernetesCompleter` outside `autocomplete.go` itself (`cmd/cyphernetes/shell.go:79`,
  `var completer = &CyphernetesCompleter{}`, later assigned to `Config.AutoComplete`).

- [ ] **Step 1: Delete the autocomplete files**

```bash
rm cmd/cyphernetes/autocomplete.go cmd/cyphernetes/autocomplete_test.go
```

`getSchemaName`, `getKindForIdentifier`, `findCanonicalKind`, and `getResourceKinds` in this file
are entirely built around `apiProvider.GetGVRCacheSnapshot()` (a method on the deleted
`*apiserver.APIServerProvider`) and the deleted `core.GvrCache`/`core.ResourceSpecs` package
vars — no generic equivalent exists yet.

- [ ] **Step 2: Replace the completer in shell.go**

Find this line in `cmd/cyphernetes/shell.go`:

```go
var completer = &CyphernetesCompleter{}
```

Replace it with:

```go
// noopCompleter is a placeholder readline.AutoCompleter. The real
// cloud-resource-aware autocomplete (CyphernetesCompleter, deleted with
// autocomplete.go) has no equivalent until a real provider exists.
type noopCompleter struct{}

func (noopCompleter) Do(line []rune, pos int) ([][]rune, int) {
	return nil, 0
}

var completer = &noopCompleter{}
```

- [ ] **Step 3: Remove the autocomplete route and handler from api.go**

In `cmd/cyphernetes/api.go`, find and remove this line from `setupAPIRoutes`:

```go
		api.GET("/autocomplete", handleAutocomplete)
```

Find and remove the entire `handleAutocomplete` function:

```go
func handleAutocomplete(c *gin.Context) {
	query := c.Query("query")
	pos := c.Query("position")

	position, err := strconv.Atoi(pos)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid position"})
		return
	}

	completer := &CyphernetesCompleter{}
	suggestions, _ := completer.Do([]rune(query), position)

	// Convert [][]rune to []string
	stringSuggestions := make([]string, len(suggestions))
	for i, suggestion := range suggestions {
		stringSuggestions[i] = string(suggestion)
	}

	c.JSON(http.StatusOK, gin.H{"suggestions": stringSuggestions})
}
```

Leave the rest of `api.go` untouched in this task — Task 7 handles its remaining fixes. If
removing `handleAutocomplete` leaves the `strconv` import unused in `api.go`, remove that import
too (check with `go build ./cmd/cyphernetes/ 2>&1 | grep "imported and not used"` after Task 7's
changes are also in place, since `api.go` won't fully compile until then — don't chase this
error in isolation now).

- [ ] **Step 4: Commit**

```bash
git add -A -- cmd/cyphernetes/autocomplete.go cmd/cyphernetes/autocomplete_test.go \
   cmd/cyphernetes/shell.go cmd/cyphernetes/api.go
git commit -m "chore(cli): remove GVR-based autocomplete

autocomplete.go's resource-kind suggestions were entirely built around
Kubernetes GVR discovery caching, with no equivalent yet. Shell
tab-completion falls back to a no-op until a real provider exists."
```

---

### Task 7: Fix api.go

**Files:**
- Modify: `cmd/cyphernetes/api.go`

**Interfaces:**
- Consumes: Task 3's `core.QueryExecutor`, `core.GetQueryExecutorInstance`,
  `(*core.QueryExecutor).Execute(ast, namespace)` (two-argument signature, no `opts`).
- Produces: a `newProvider() (provider.Provider, error)` helper function in this file, used by
  `handleQuery` and `handleConvertResourceName`.

- [ ] **Step 1: Remove the apiserver and Kubernetes imports, add the provider import**

At the top of `cmd/cyphernetes/api.go`, remove:

```go
	"github.com/avitaltamir/cyphernetes/pkg/provider/apiserver"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/tools/clientcmd"
```

Add:

```go
	"github.com/avitaltamir/cyphernetes/pkg/provider"
```

Leave `"context"`, `"encoding/json"`, `"fmt"`, `"net/http"`, `"sort"`, `"strconv"`,
`"github.com/avitaltamir/cyphernetes/pkg/core"`, `"github.com/gin-gonic/gin"` as they are for
now — Step 5 below tells you exactly which of these become unused after the rest of this task's
deletions, and to remove only those.

- [ ] **Step 2: Add the shared provider stub**

Add this function (anywhere in the file, e.g. near the top after the type declarations):

```go
// newProvider returns an error until a real cloud provider is wired up — that
// lands in a later sub-project.
func newProvider() (provider.Provider, error) {
	return nil, fmt.Errorf("no provider configured yet — cloud provider support lands in a later sub-project")
}
```

- [ ] **Step 3: Fix handleQuery**

Replace:

```go
	// Create the API server provider
	p, err := apiserver.NewAPIServerProviderWithOptions(&apiserver.APIServerProviderConfig{})
	if err != nil {
		fmt.Printf("Provider error: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Error creating provider: %v", err)})
		return
	}
```

with:

```go
	// Create the provider
	p, err := newProvider()
	if err != nil {
		fmt.Printf("Provider error: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Error creating provider: %v", err)})
		return
	}
```

Then find:

```go
	result, err := executor.Execute(ast, core.Namespace, core.WithDryRun(DryRun))
```

and replace with:

```go
	result, err := executor.Execute(ast, core.Namespace)
```

- [ ] **Step 4: Fix handleConvertResourceName**

Replace the whole function body's provider/GVR logic:

```go
	p, err := apiserver.NewAPIServerProviderWithOptions(&apiserver.APIServerProviderConfig{
		Context: core.KubeContext,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not create API server provider"})
		return
	}
	gvr, err := p.FindGVR(resourceName)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"singular": gvr.Resource})
```

with:

```go
	_, err := newProvider()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
```

- [ ] **Step 5: Delete handleGetContext, handleGetNamespaces, handleSetNamespace, and the ContextInfo type**

Delete these three whole functions (`handleGetContext`, `handleGetNamespaces`,
`handleSetNamespace` — find each with `grep -n "^func handleGetContext\|^func handleGetNamespaces\|^func handleSetNamespace" cmd/cyphernetes/api.go` and delete from the `func` line to its
closing `}`), the `ContextInfo` struct declaration, and their three route registrations in
`setupAPIRoutes`:

```go
		api.GET("/context", handleGetContext)
```
```go
		api.GET("/namespaces", handleGetNamespaces)
		api.POST("/namespace", handleSetNamespace)
```

Leave `handleSetConfig` and `handleGetConfig` untouched — they only read/write the `DryRun`
package var and don't reference Kubernetes.

- [ ] **Step 6: Remove now-unused imports**

Run: `go build ./cmd/cyphernetes/ 2>&1 | grep "imported and not used"`

For each import it reports (likely candidates given the deletions above: `"context"` — only used
in the deleted `handleGetNamespaces`'s `context.TODO()`; `"sort"` — only used in the deleted
`handleGetNamespaces`'s `sort.Strings`; `"strconv"` — only used in the deleted
`handleAutocomplete` from Task 6), remove that import line. Do not remove any import the build
doesn't flag.

- [ ] **Step 7: Verify**

Run: `go build ./cmd/cyphernetes/ 2>&1 | head -30`
Expected: remaining errors (if any) come only from `shell.go`, `query.go`, `web.go` — files this
task doesn't touch, fixed in Task 8. `api.go` itself should contribute zero errors to the output.

- [ ] **Step 8: Commit**

```bash
git add -A -- cmd/cyphernetes/api.go
git commit -m "fix(cli): update api.go for the new Provider interface

Provider construction now goes through a stub that errors clearly.
Removed handleGetContext/handleGetNamespaces/handleSetNamespace — pure
kubeconfig/Kubernetes API reads with no equivalent yet."
```

---

### Task 8: Fix shell.go, query.go, web.go, and kubectl-cypher/main.go

**Files:**
- Modify: `cmd/cyphernetes/shell.go`, `cmd/cyphernetes/query.go`, `cmd/cyphernetes/web.go`,
  `cmd/kubectl-cypher/main.go`

**Interfaces:**
- Consumes: Task 3's `(*core.QueryExecutor).Execute(ast, namespace)` (two-argument signature).
- Produces: a `newProvider() (provider.Provider, error)` helper in each of the two `main`
  packages (`cmd/cyphernetes` already has one from Task 7 — reuse it in `shell.go`/`query.go`/
  `web.go`, all the same package; `cmd/kubectl-cypher/main.go` is a separate `main` package and
  needs its own copy), and a stubbed `getCurrentContextFromConfig` in `shell.go`.

- [ ] **Step 1: Fix shell.go's provider construction (two call sites)**

`cmd/cyphernetes/shell.go` has two places constructing an `apiserver` provider (verified at
lines 60 and 376 in the current file — search for `apiserver.NewAPIServerProviderWithOptions` to
find both, since line numbers shift as earlier tasks edit the file). Each looks like:

```go
		provider, err := apiserver.NewAPIServerProviderWithOptions(&apiserver.APIServerProviderConfig{
			...
		})
```

Replace each with a call to the same `newProvider()` helper Task 7 added to `api.go` (same
package, so it's already in scope — no new declaration needed here):

```go
		provider, err := newProvider()
```

Remove the `"github.com/avitaltamir/cyphernetes/pkg/provider/apiserver"` import if `shell.go`
imports it separately (check with `grep -n "pkg/provider/apiserver" cmd/cyphernetes/shell.go` —
if the import is file-scoped, i.e. every Go file has its own import block, remove it from this
file too even though `api.go` no longer needs it either).

- [ ] **Step 2: Fix shell.go's Execute call**

Find:

```go
	results, err := executor.Execute(ast, core.Namespace, core.WithDryRun(DryRun))
```

Replace with:

```go
	results, err := executor.Execute(ast, core.Namespace)
```

- [ ] **Step 3: Stub getCurrentContextFromConfig**

Replace the body of `getCurrentContextFromConfig` (which reads kubeconfig via `clientcmd`) with:

```go
func getCurrentContextFromConfig() (string, string, error) {
	return "", "", nil
}
```

Remove the `"k8s.io/client-go/tools/clientcmd"` import and the blank
`_ "k8s.io/client-go/plugin/pkg/client/auth/oidc"` import from `shell.go` if this was their only
use (check with `go build` after this step, per Step 6 below).

This keeps the shell starting up and rendering its prompt (context/namespace just show as empty)
rather than erroring on every prompt render — deleting this function outright would break shell
startup, unlike the API handlers in Task 7 which fail once per request.

- [ ] **Step 4: Fix query.go's provider construction and Execute call**

`cmd/cyphernetes/query.go` has two `apiserver.NewAPIServerProviderWithOptions` call sites and one
`executor.Execute(..., core.WithDryRun(DryRun))` call (verified at the current lines 41, 63, and
106 — line numbers will have shifted). Apply the same two fixes as Steps 1–2 above: replace
provider construction with `newProvider()`, replace the `Execute` call to drop the
`core.WithDryRun(DryRun)` argument.

- [ ] **Step 5: Fix web.go's provider construction**

`cmd/cyphernetes/web.go` constructs a provider via `apiserver.NewAPIServerProviderWithOptions`
(verified at the current line 90). Apply the same fix as Step 1.

- [ ] **Step 6: Remove now-unused imports across the four files**

Run: `go build ./cmd/cyphernetes/ 2>&1`
Expected: no more "package pkg/provider/apiserver" or Kubernetes-package errors. Fix any
remaining "imported and not used" errors by removing that specific import line — do not remove
any import the build doesn't flag.

- [ ] **Step 7: Fix kubectl-cypher/main.go**

`cmd/kubectl-cypher/main.go` is a separate `main` package (its own binary) — it cannot reuse
`cmd/cyphernetes`'s `newProvider()`. Add its own copy near the top of the file:

```go
// newProvider returns an error until a real cloud provider is wired up — that
// lands in a later sub-project.
func newProvider() (provider.Provider, error) {
	return nil, fmt.Errorf("no provider configured yet — cloud provider support lands in a later sub-project")
}
```

Replace its `apiserver.NewAPIServerProviderWithOptions` call site (verified at the current line
64) with `newProvider()`. Replace:

```go
	results, err := executor.Execute(ast, core.Namespace, core.WithDryRun(DryRun))
```

with:

```go
	results, err := executor.Execute(ast, core.Namespace)
```

Update its imports: remove `"github.com/avitaltamir/cyphernetes/pkg/provider/apiserver"`, add
`"github.com/avitaltamir/cyphernetes/pkg/provider"` if not already present (needed for the
`provider.Provider` return type in the new `newProvider` function).

- [ ] **Step 8: Verify the whole cmd/ tree**

Run: `go build ./cmd/... 2>&1`
Expected: clean, zero errors.

- [ ] **Step 9: Commit**

```bash
git add -A -- cmd/cyphernetes/shell.go cmd/cyphernetes/query.go cmd/cyphernetes/web.go \
   cmd/kubectl-cypher/main.go
git commit -m "fix(cli): update shell/query/web/kubectl-cypher for the new Provider interface

Provider construction goes through the same not-yet-configured stub
pattern as api.go. Shell's kubeconfig-based context resolution is
stubbed (returns empty, not an error) so the shell still starts.
Dropped WithDryRun from every Execute call — no mutation, no dry-run."
```

---

### Task 9: Final verification

**Files:** none (verification only).

**Interfaces:** none.

- [ ] **Step 1: Full build**

Run: `go build ./... 2>&1`
Expected: zero errors, whole repository.

- [ ] **Step 2: Full test suite**

Run: `go test ./... 2>&1 | tail -40`
Expected: every remaining package passes. (`operator/` and `pkg/core/e2e/` no longer exist, so
they're absent from the output rather than failing.)

- [ ] **Step 3: gofmt and vet**

Run: `gofmt -l .` — expected: no output (or only pre-existing CRLF-related entries unrelated to
this plan's changes — compare against `git stash` / `git diff` if anything unexpected shows up).
Run: `go vet ./...` — expected: clean.

- [ ] **Step 4: If everything is clean, no commit needed for this task** — it's verification-only.
  If Step 1, 2, or 3 surfaces a problem, fix it in the file(s) it names, re-run the failing step,
  and commit the fix with a message describing what was missed (e.g. "fix(cli): remove
  now-unused import missed in Task 8").
