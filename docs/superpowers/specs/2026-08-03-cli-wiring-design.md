# CLI Wiring — Design

## Context

This is the fifth and final sub-project of the original CypherCloud rewrite roadmap. The first four
built, in order: the cloud-agnostic `Provider` interface and `Config` system, removed all
Kubernetes-specific code, implemented the Azure provider (`pkg/provider/azure`, backed by Azure
Resource Graph, [PR #1](https://github.com/TrimTechBr/cyphercloud/pull/1)), and implemented the
AST→KQL compiler (`pkg/compiler/kql`, [PR #2](https://github.com/TrimTechBr/cyphercloud/pull/2),
stacked on PR #1). Every piece needed to run a real query against real Azure resources now exists —
none of it is connected. `cmd/cyphercloud`'s `newProvider()` stub always errors "no provider
configured yet," and `pkg/core/engine.go`'s `QueryExecutor.Execute` always errors "not yet
implemented." This sub-project wires everything together so `cyphercloud query "MATCH ..."` and
`cyphercloud shell` actually execute against Azure.

The full CypherCloud rewrite is sequenced as five sub-projects:
1. Provider interface & Config (done)
2. Remove Kubernetes provider (done)
3. Azure provider (done — [PR #1](https://github.com/TrimTechBr/cyphercloud/pull/1))
4. AST→KQL compiler (done — [PR #2](https://github.com/TrimTechBr/cyphercloud/pull/2))
5. **CLI wiring (this document)**

## Goals

- `cmd/cyphercloud`'s `query`, `shell`, and `web` commands construct a real `provider.Provider`
  (Azure, today) from `--cloud`/`--profile` CLI flags (new, persistent on `rootCmd`) resolved
  through the existing `pkg/config` precedence chain, and actually execute queries against it.
- A new `pkg/executor` package replaces `pkg/core`'s `QueryExecutor`/`Execute`/
  `GetQueryExecutorInstance` (deleted — Kubernetes-era dead weight, including a pre-existing bug
  where every CLI command constructed the provider twice and silently discarded the first) with a
  plainly-constructed, non-singleton orchestrator: parse → resolve scope → compile → execute →
  shape results.
- `pkg/compiler/kql`'s `Compile` gains a second return value, `QueryShape`, describing the MATCH
  pattern's node variables (with resolved canonical type) and relationships (with the label as
  written) — enough for `pkg/executor` to reconstruct a real `core.Graph{Nodes, Edges}` from flat
  query result rows, not just a flat data dump.
- Two new `cyphercloud config` subcommands (`set-cloud`, `set-profile`) close the gap the existing
  `config.Resolve` error message already promises ("use --cloud or run 'cyphercloud config
  set-cloud <cloud>'") but that doesn't exist anywhere yet.
- Kubernetes-vestigial CLI flags with zero remaining effect on query execution and no other
  dependents (`--namespace`, `-A`/`--all-namespaces`, `--context`) are removed, along with the
  `pkg/core` package vars that backed them. `--dry-run`/`DryRun` is explicitly **not** touched —
  see Non-Goals.
- Manual validation against the real Azure subscription: a compiled `cyphercloud` binary actually
  running `query`/`shell` end to end, including a relationship query, confirming `Graph` comes out
  populated correctly — the capstone integration test closing out all five sub-projects.

## Non-Goals

- A `cyphercloud config show`/`list` read command — the global config file is small, hand-editable
  YAML; `set-cloud`/`set-profile` are the only new subcommands. A read command can be added later
  if it's ever actually missed.
- Rewriting `docs/docs/*.md`'s still-entirely-Kubernetes-flavored content (`--context`,
  `:getpo` macros, etc.) — that's the separately-tracked, deferred "documentation content rewrite"
  sub-project split off during the rename sub-project, not this one. This sub-project only touches
  what's necessary for the CLI to compile and run correctly.
- Rewriting `default_macros.txt`'s Kubernetes-shaped macros (`:getpo`, `:getdeploy`, etc.) — real
  gap, out of scope here; macros are a separate feature surface untouched by this wiring pass.
- Implementing the `\rr`/`\rl` (list relationship rules) shell commands for real — they'll keep
  their current "not available" stub. `pkg/compiler/kql`'s relationship table is unexported and
  this sub-project doesn't add an accessor for it; a nice-to-have for later, not required to make
  queries run.
- A second cloud provider (AWS/GCP) — `newExecutor`'s cloud switch has exactly one case, `"azure"`,
  erroring clearly for anything else. Adding a second case is trivial once a second provider
  exists, but none does yet.
- Graph reconstruction for aggregate (`COUNT`/`SUM`) queries — an aggregate `RETURN` collapses to
  one summary row with no per-row node identity, so `QueryShape` is empty and `Graph` comes back
  empty for these queries. This is a natural consequence of what aggregation means, not a
  deferred feature.
- **Removing `--dry-run`/`DryRun`.** Originally scoped for removal alongside the other
  Kubernetes-vestigial flags, but `web/src/components/QueryInput.tsx` actively fetches and toggles
  it via the `GET`/`POST /api/config` endpoints (`handleGetConfig`/`handleSetConfig` in `api.go`) —
  confirmed by reading the frontend source, not assumed. Removing it would 404 a real, working UI
  element for no benefit this sub-project needs. `DryRun`, its CLI flag, and both API handlers are
  left exactly as they are: inert (nothing reads `DryRun` back to change execution — true today,
  stays true after this sub-project) but functional as a toggle. Revisit only alongside an actual
  frontend content pass, not as a side effect of backend wiring.

## Architecture

### Package layout and dependency direction

```
pkg/executor/
  executor.go       # Executor struct, New(), Execute() — the orchestrator
  result.go         # Result type, Graph-building from QueryShape + result rows
  executor_test.go
  result_test.go
```

`pkg/executor` imports `pkg/core` (AST types, `ParseQuery` if needed by callers), `pkg/provider`
(interfaces), `pkg/compiler/kql` (`Compile`, `QueryShape`), and `pkg/config` (`ProfileConfig`,
`ResolveScope`). Nothing imports `pkg/executor` except `cmd/cyphercloud` — no cycle, same DAG shape
already established for `pkg/compiler/kql`.

**Why this can't live in `pkg/core`:** `pkg/compiler/kql` imports `pkg/core` for the AST types. If
`pkg/core`'s `QueryExecutor.Execute` called `kql.Compile` directly, `pkg/core` would import
`pkg/compiler/kql`, which imports `pkg/core` — a cycle. This is exactly the situation the KQL
compiler's own design doc flagged as deferred to this sub-project. The fix is the same kind of
sibling top-level package already used for `pkg/compiler/kql` itself: an orchestration layer above
both `pkg/core` and `pkg/compiler/kql`, not inside either.

`pkg/core.QueryExecutor`, `NewQueryExecutor`, `Execute`, `GetQueryExecutorInstance`, and the
package vars `Namespace`/`KubeContext`/`AllNamespaces` are **deleted**. `pkg/core.QueryResult`,
`Graph`, `Node`, `Edge` **stay** (in `pkg/core`, since callers already reference `core.Graph`
etc.) — only the executor scaffolding around them moves.

## Components

### `pkg/executor.Executor`

```go
type Executor struct {
    provider      provider.Provider
    profileConfig config.ProfileConfig
}

func New(p provider.Provider, profileConfig config.ProfileConfig) *Executor {
    return &Executor{provider: p, profileConfig: profileConfig}
}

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

Constructed once per CLI invocation (`query`, `web`) or once per shell session (`shell`) — never a
process-wide singleton. `sync.Once` and the double-construction-of-provider bug it was hiding
(`query.go`/`shell.go` each called `newProvider()` twice; the second call's provider was silently
discarded since `GetQueryExecutorInstance` only ever used the first) both go away by construction.

### `pkg/compiler/kql`: `QueryShape`

```go
type NodeShape struct {
    Variable string // the Cypher variable name, e.g. "v"
    Kind     string // the resolved canonical type, e.g. "Microsoft.Compute/virtualMachines"
}

type RelationshipShape struct {
    FromVariable string
    ToVariable   string
    Kind         string // the relationship label as written, e.g. "CONTAINS" (cosmetic only —
                         // never consulted for join lookup, matching the existing label-ignored
                         // design)
}

type QueryShape struct {
    Nodes         []NodeShape
    Relationships []RelationshipShape
}

func Compile(ctx context.Context, ast *core.Expression, scope provider.Scope, resolver ResourceTypeResolver) (provider.CompiledQuery, QueryShape, error)
```

`Compile`'s existing dispatch already resolves every node's canonical type (via
`ResourceTypeResolver`) and already has the full node/relationship list from the `MatchClause` —
`QueryShape` is built from information `Compile` already computes, not new resolution work.

**Hidden shape columns.** For a non-aggregate `RETURN`, `compileReturnClause` (extended to accept
the MATCH clause's node list) appends `__shape_<var>_id = <var>.id, __shape_<var>_name =
<var>.name` to the *same* `project` stage's parts list, for every node variable in the pattern —
not a separate trailing stage, since a later `project` can't see a column an earlier `project`
already dropped. These columns are never part of what the user asked for in `RETURN`;
`pkg/executor` strips any key with a `__shape_` prefix out of the row before building the
user-facing `Data`, using them separately to build `Graph`. For an aggregate `RETURN`
(`COUNT`/`SUM`), no shape columns are added and `QueryShape` comes back with empty `Nodes`/
`Relationships` — an aggregate result has no per-row node identity to build a graph from.

### `pkg/executor.buildQueryResult`

```go
func buildQueryResult(result provider.QueryResult, shape kql.QueryShape) core.QueryResult {
    data := make(map[string]interface{})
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

Nodes are deduplicated by ID across rows (the same VM can appear once per NIC it has, for a
relationship query); edges are not deduplicated (each row's join contributes one edge — a
duplicate edge between the same two IDs is harmless and reflects the query's own row multiplicity,
not a bug to hide). `Data`'s exact per-row keying (`row_0`, `row_1`, ...) is an implementation
detail the plan can adjust — the constraint is "the shape columns never leak into it," not the
specific key format.

### `pkg/config.GlobalConfigPath` (new)

Neither `LocalPath` nor `GlobalPath` in `config.ResolveOptions` has ever had a real value supplied
by any caller — they're plain strings the caller is trusted to resolve (confirmed: no existing
helper turns `~/.cyphercloud/config` into a real path anywhere in `pkg/config`). This sub-project
adds the one missing piece:

```go
// GlobalConfigPath returns the path to the user's global CypherCloud config file
// (<home>/.cyphercloud/config), resolving the home directory via os.UserHomeDir().
func GlobalConfigPath() (string, error)
```

Used by both `newExecutor` and the new `config set-cloud`/`set-profile` commands, so both read and
write the same file. The local path stays the literal relative string `.cyphercloud/config` — no
resolution needed, it's already relative to the working directory.

### `cmd/cyphercloud`: provider/executor construction

```go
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

`--cloud`/`--profile` are registered as **persistent flags on `rootCmd`** (same level as
`--loglevel`), so `cyphercloud --cloud azure query "..."` and `cyphercloud --cloud azure shell`
both work — matching the CLI shape from this project's original design conversation.

`query.go`, `shell.go`, `web.go`, `api.go` each call `newExecutor(cmd)` exactly once (query/web:
once per invocation; shell: once at session start, reused for every line typed) and call
`executor.Execute(ctx, ast)` instead of `core.GetQueryExecutorInstance(...).Execute(ast,
core.Namespace)`. The existing test-injection vars (`parseQuery`, `newQueryExecutor`,
`executeMethod`) are replaced with an equivalent `newExecutorFunc` seam.

### `cmd/cyphercloud config` subcommands

```go
var configCmd = &cobra.Command{Use: "config", Short: "Manage CypherCloud configuration"}

var configSetCloudCmd = &cobra.Command{
    Use:  "set-cloud <cloud>",
    Args: cobra.ExactArgs(1),
    RunE: func(cmd *cobra.Command, args []string) error {
        profile, _ := cmd.Flags().GetString("profile")
        path, err := config.GlobalConfigPath()
        if err != nil {
            return err
        }
        return config.SetCurrent(path, args[0], profile) // profile == "" means "resolve a default"
    },
}

var configSetProfileCmd = &cobra.Command{
    Use:  "set-profile <profile>",
    Args: cobra.ExactArgs(1),
    RunE: func(cmd *cobra.Command, args []string) error {
        path, err := config.GlobalConfigPath()
        if err != nil {
            return err
        }
        return config.SetProfile(path, args[0])
    },
}
```

New `pkg/config` functions:

```go
// SetCurrent loads the config at path (creating a fresh Config if the file doesn't exist yet),
// sets Current to "<cloud>/<profile>" (using Clouds[cloud].DefaultProfile, or the literal
// "default" if that's also unset, when profile == ""), ensures Clouds[cloud] exists, and writes
// the result back to path.
func SetCurrent(path, cloud, profile string) error

// SetProfile loads the config at path, changes only the profile half of Current (keeping the
// existing cloud), and writes the result back. Errors if Current has no cloud set yet (nothing
// to attach the new profile to — the user needs set-cloud first).
func SetProfile(path, profile string) error
```

### Kubernetes-vestigial flag removal

`root.go`: remove `-n/--namespace`, `-A/--all-namespaces`, `--context` flag registrations and
their backing vars (`core.Namespace`, `core.KubeContext`, `core.AllNamespaces` in
`pkg/core/engine.go`, deleted alongside the rest of that file's cleanup). `shell.go`'s `\n
<namespace>` backslash-command (which sets `core.Namespace`) and its `printHelp()` entry are
removed too, along with `getCurrentContext`/`getCurrentContextFromConfig` (already a no-op stub
returning empty values — `ctx`/`shellPrompt()` fall back to an empty context label, which the
prompt already renders sensibly since `ctx` being `""` was already a reachable state). `--dry-run`/
`DryRun` is untouched (see Non-Goals) — `core.NoColor`, `core.LogLevel`, `core.OutputFormat`,
`core.CleanOutput` are unrelated to Kubernetes (generic CLI output/formatting state) and are also
untouched.

## Data Flow

1. User runs `cyphercloud [--cloud azure] [--profile prod] query "MATCH (v:vm) RETURN v.name"` (or
   `shell`, or `web`).
2. The command calls `newExecutor(cmd)`: resolves `Selection` via `config.Resolve`, resolves
   `ProfileConfig` via `config.ResolveProfileConfig`, constructs the Azure provider via
   `azure.New()`, wraps both in `executor.New(...)`.
3. The command parses the query text via `core.ParseQuery` (unchanged) into `*core.Expression`.
4. `executor.Execute(ctx, ast)` runs: `ListScopes` → `config.ResolveScope` (using `ast.Contexts`
   from any `IN` clause) → `kql.Compile` → `NativeQuery` → `buildQueryResult`.
5. The command renders `core.QueryResult{Data, Graph}` the same way it already does today (JSON/
   YAML/raw formatting in `query.go`; shell's existing result-printing path; the web API's JSON
   response) — this sub-project doesn't change how results are displayed, only how they're
   produced.

## Error Handling

| Condition | Behavior |
|---|---|
| `config.Resolve` fails (no cloud configured anywhere) | Existing clear error, unchanged, surfaced directly to the CLI |
| `sel.Cloud` isn't `"azure"` | Clear "unsupported cloud" error naming what was requested |
| `azure.New()` fails (credential resolution) | Wrapped with context, surfaced directly |
| Provider doesn't implement `NativeGraphQuerier` | Clear error (currently unreachable — Azure always implements it — but keeps the Tier1/Tier2 contract honest for a future Tier-1-only provider) |
| `ListScopes`/`ResolveScope`/`Compile`/`NativeQuery` fail | Each wrapped with a stage-naming prefix (`"listing accessible scopes: %w"` etc.), never swallowed |
| `config set-profile` with no cloud set yet | Clear error directing the user to `set-cloud` first |

## Testing

**Unit tests (no network):** `pkg/executor` tests use a fake `provider.Provider` +
`provider.NativeGraphQuerier` (capturing the `CompiledQuery` it was called with, like the fake
clients already used in `pkg/provider/azure`'s tests) to verify: scope resolution is invoked with
the right arguments, `Execute` surfaces each stage's errors distinctly, and `buildQueryResult`
correctly strips `__shape_` columns into `Graph` while leaving `Data` clean — covering: a
single-node query (one node, no edges), a relationship query (two nodes, one edge, dedup checked
with a repeated node ID across two rows), and an aggregate query (empty `Graph`). `pkg/compiler/
kql`'s existing exact-string tests are extended to also assert the returned `QueryShape` for every
existing MATCH-shape test case. `pkg/config`'s new `SetCurrent`/`SetProfile` get tests covering:
fresh file creation, updating an existing file, default-profile resolution, and the
no-cloud-yet error from `SetProfile`.

**Manual validation against the real Azure subscription:** build the real `cyphercloud` binary and
run, against the actual subscription already used throughout this project's validation steps:
a one-shot `query` command with a simple kinded MATCH+WHERE+RETURN+LIMIT, a relationship query
(confirming `Graph.Nodes`/`Edges` come back populated and edges connect the right node IDs), a
`COUNT`/`SUM` query (confirming `Graph` comes back empty, not broken), and a `shell` session
running at least two queries in sequence (confirming the executor is genuinely reused across
queries in a session, not reconstructed each time). This is the final validation step of the
entire five-sub-project rewrite — the first time the compiled binary itself, not just Go unit
tests, is confirmed to work end to end.
