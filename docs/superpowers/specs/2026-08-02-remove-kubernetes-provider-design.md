# Remove Kubernetes Provider — Design

## Context

This is the second sub-project of the CypherCloud rewrite (fork of
[cyphernetes](https://github.com/AvitalTamir/cyphernetes)). The first sub-project
([2026-08-02-provider-config-design.md](2026-08-02-provider-config-design.md)) built the
cloud-agnostic `Provider` interface (Tier 1 required + Tier 2 optional `NativeGraphQuerier`)
and the `Config` system, replacing `pkg/provider/interface.go` in place. That intentionally
broke compilation of `pkg/provider/apiserver` (the Kubernetes implementation) and everything
depending on it — accepted at the time, with the explicit understanding that the branch would
not merge to `main` until this sub-project closed the gap.

This sub-project closes that gap: it removes the Kubernetes-specific code the new interface
made obsolete, and gets the repository building cleanly again.

The full CypherCloud rewrite is sequenced as five sub-projects:
1. Provider interface & Config (done)
2. **Remove Kubernetes provider (this document)**
3. Azure provider (auth + Azure Resource Graph client)
4. AST→KQL compiler (the real Tier 2 execution path)
5. CLI wiring (`--cloud` flag, end-to-end query execution)

## Goals

- Delete every Kubernetes-specific piece the new `Provider` interface obsoletes: the operator
  (`operator/`), the Kubernetes provider implementation (`pkg/provider/apiserver`), and
  `pkg/core`'s mutation-execution and Tier 1 (JSONPath/discovery-based) query engine.
- Get `go build ./...` passing cleanly across the whole repository — undoing the intentional,
  temporary breakage from the previous sub-project.
- Leave `pkg/core`'s cloud-agnostic surface (lexer, parser, AST types, temporal expressions,
  JSONPath projection, columnar result processing, graph assembly, aggregation) untouched and
  working, since none of it is Kubernetes-specific.
- Leave a minimal `QueryExecutor` shape in `engine.go` that compiles against the new `Provider`
  interface and fails clearly and explicitly when asked to execute a query, since no real
  execution engine exists yet (that's sub-project 4).

## Non-Goals

- Building the Azure provider (sub-project 3) or the AST→KQL compiler (sub-project 4) — this
  sub-project produces no working query execution, by design.
- Making the CLI (`cmd/cyphernetes`, `cmd/kubectl-cypher`) meaningfully usable — it will compile
  and its command structure (flags, subcommands) survives, but running an actual query returns a
  clear "not implemented yet" error until sub-projects 3–5 land.
- Rebuilding a generic Tier 1 (JSONPath-matching, discovery-based) execution engine for clouds
  without a native query capability (relevant only once a second cloud like AWS/GCP is in scope)
  — deferred to a future sub-project if and when that need is real. Reviving that machinery now,
  with no consumer, is speculative work this sub-project explicitly does not do.
- Removing the still-unexecuted CREATE/SET/DELETE clause *grammar* from the parser/AST
  (`pkg/core/parser.go`, `pkg/core/types.go`) — decided in the previous sub-project to leave the
  grammar in place (harmless, unused) rather than trim it. Only clause *execution* is removed.

## What Gets Deleted

- `operator/` — the entire directory (CRD, controller-runtime reconciler, Helm chart, RBAC,
  e2e tests). Kubernetes-native, no equivalent planned for a cloud-agnostic tool.
- `pkg/provider/apiserver/` — the Kubernetes `Provider` implementation. Superseded by the new
  interface; a Kubernetes implementation is not part of this project's goals.
- `pkg/core/get.go`, `relationship.go`, `relationship_match.go`, `relationship_types.go`,
  `kind_resolution.go`, `cache.go` — the Tier 1 JSONPath-matching, discovery-caching execution
  engine. Built entirely around Kubernetes conventions (`ownerReferences`, label selectors, GVR
  discovery) with no current consumer: Azure (the only near-term target) uses the Tier 2 native
  query path exclusively.
- `pkg/core/set.go`, `dryrun_test.go` — mutation execution and its dry-run tests. No mutation
  capability anywhere in this project.
- `pkg/core/multicontext.go` — its per-context fan-out-and-merge execution model
  (`ExecuteMultiContextQuery`, `GetContextQueryExecutor`, `prefixVariables`) is superseded by
  the previous sub-project's `Scope`/`ResolveScope` design: a query's `IN` clause now resolves
  to a single `provider.Scope{Contexts: [...]}` carried in one `CompiledQuery`, not N separate
  provider instances each re-running the query. This file cannot compile against the new
  interface (`CreateProviderForContext` no longer exists) and reviving its model would
  contradict the already-built `Scope` design, so it is deleted rather than adapted.
- `pkg/core/e2e/` (entire directory) and `pkg/core` test files whose tests exercise only
  deleted internals: `execution_hardening_test.go`, `execution_paths_test.go`,
  `helper_hardening_test.go`, `kind_resolution_test.go`, `relationship_test.go`. Individual test
  functions in files that otherwise survive (e.g. `query_test.go`'s kindless-node-rewriting
  test, which depends on the deleted `kind_resolution.go`) are removed without deleting the
  whole file when the rest of that file exercises surviving code.
- `cmd/cyphernetes/operator.go` and its test — the CLI subcommand for installing the operator.

## What Survives Unchanged

Confirmed by grep — none of these reference Kubernetes packages, `GvrCache`, `ResourceSpecs`,
or any symbol being deleted: `pkg/core/lexer.go`, `parser.go`, `types.go`, `temporal.go`,
`columnar.go`, `graph.go`, `resource_helpers.go`, `state.go`, `aggregate.go`, and their test
files.

A later fix-wave pass (final review of this branch) found this list was inaccurate for three
files and corrected it:
- `pkg/core/query.go` was not left unchanged — everything in it was deleted in an earlier pass,
  leaving only `package core` (14 bytes) with nothing else worth keeping. The fix-wave pass
  deleted the file outright.
- `pkg/core/jsonpath.go` was not left unchanged — it was trimmed by ~144 lines, keeping only
  `fixCompiledPath` and `JsonPathCompileAndLookup` and removing the mutation and Tier-1-only
  functions.
- `pkg/core/utils.go` was not left unchanged either — its `Map`/`Find` helpers had exactly two
  production callers (`listRelationshipRules`/`describeRelationshipRule` in
  `cmd/cyphernetes/shell.go`), both already stubbed out with a "not implemented" error, and their
  only tests were deleted earlier. The fix-wave pass deleted the file outright.

## `engine.go`: rewritten to a minimal stub

Keeps: `Node`, `Edge`, `Graph`, `QueryResult` types; `QueryExecutor` struct (holding a
`provider.Provider`); `NewQueryExecutor`; `GetQueryExecutorInstance` (with the
`InitGVRCache`/`InitResourceSpecs`/`InitializeRelationships` calls removed, since those
functions no longer exist).

Removed: the `k8s.io/apimachinery` import and `GvrCache map[string]schema.GroupVersionResource`
package var (Kubernetes-specific); `ExecuteOption`/`executeOptions`/`WithDryRun` (no mutation);
`GetContextQueryExecutor` (superseded, see multicontext.go above); the entire multi-hundred-line
kindless-node-rewriting and expanded-result-merging body of `Execute`.

`Execute` becomes:

```go
func (q *QueryExecutor) Execute(ast *Expression, namespace string, opts ...ExecuteOption) (QueryResult, error) {
	return QueryResult{}, fmt.Errorf("query execution not yet implemented — the Azure provider and query compiler land in a later sub-project")
}
```

(`opts ...ExecuteOption` is kept as a no-op parameter for now so callers in `cmd/` don't need
signature changes yet; `ExecuteOption` itself becomes an empty marker type with no fields, since
`WithDryRun` — its only constructor — is removed. If nothing in the codebase constructs an
`ExecuteOption` after this change, the parameter and type are dropped entirely instead — the
implementation plan will confirm which by grepping call sites.)

## `cmd/` changes

`cmd/cyphernetes/operator.go` and its test are deleted (see above). The remaining command files
(`api.go`, `autocomplete.go`, `shell.go`, `query.go`, `web.go`) keep their command structure
(cobra flags, subcommand wiring) but their provider-construction code — which today calls
`apiserver.NewAPIServerProvider*` — is replaced with a small shared helper that returns a clear
"no provider configured yet" error, so `go build ./...` succeeds without any of these commands
being meaningfully runnable. `cmd/kubectl-cypher/main.go` gets the same treatment.

## Testing

No new behavior is introduced, so there are no new tests to write. The acceptance bar is:
`go build ./...` succeeds with zero errors across the whole repository, and `go test ./...`
(excluding the deleted `operator/` and `pkg/core/e2e` — those directories no longer exist)
passes for everything that remains.
