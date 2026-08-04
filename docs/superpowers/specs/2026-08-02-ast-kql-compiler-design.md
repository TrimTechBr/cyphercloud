# AST→KQL Compiler — Design

## Context

This is the fourth sub-project of the CypherCloud rewrite. The first three built the cloud-agnostic
`Provider` interface + `Config` system, removed all Kubernetes-specific code, and implemented the
Azure provider (`pkg/provider/azure`, backed by Azure Resource Graph and the Subscriptions API,
merged via [PR #1](https://github.com/TrimTechBr/cyphercloud/pull/1)). This sub-project builds the
missing piece between them: a compiler that walks the already-parsed Cypher-like AST
(`pkg/core`'s `*Expression`) and produces the KQL query text (`provider.CompiledQuery.Raw`) that
the Azure provider's `NativeQuery` executes.

The full CypherCloud rewrite is sequenced as five sub-projects:
1. Provider interface & Config (done)
2. Remove Kubernetes provider (done)
3. Azure provider (done — [PR #1](https://github.com/TrimTechBr/cyphercloud/pull/1))
4. **AST→KQL compiler (this document)**
5. CLI wiring (`--cloud` flag, wiring the compiler and Azure provider into
   `cmd/cyphercloud`'s `newProvider()` stub and `pkg/core/engine.go`'s `QueryExecutor.Execute`)

## Goals

- A new package, `pkg/compiler/kql`, exposing a single entry point:
  ```go
  func Compile(ctx context.Context, ast *core.Expression, scope provider.Scope, resolver ResourceTypeResolver) (provider.CompiledQuery, error)
  ```
- Support for the subset of the parsed grammar that makes sense against a read-only Azure Resource
  Graph backend: `MATCH` (kinded and kindless nodes, a small hand-mapped set of relationship
  patterns), `WHERE` (all current comparison operators, negation, temporal expressions), `RETURN`
  (projection, aliasing, `COUNT`/`SUM` aggregation, `ORDER BY`, `LIMIT`, `SKIP`/`OFFSET`).
- A small, explicit relationship table (6 entries) covering the most common VM/network graph:
  vm↔nic, vm↔disk, nic↔subnet, nic↔publicip, subnet↔vnet, aks↔vnet.
- Fully unit-testable without network access — a fake `ResourceTypeResolver` stands in for any
  real provider.
- A manual (non-CI) validation step running a handful of representative compiled queries against
  the real Azure subscription via the already-built Azure provider, to catch KQL syntax errors
  that unit tests (which only check the generated string) cannot.

## Non-Goals

- Wiring this compiler into `pkg/core/engine.go`'s `QueryExecutor.Execute` or into
  `cmd/cyphercloud` — that is sub-project 5's job, mirroring how sub-project 3 left the Azure
  provider unwired from the CLI. This sub-project delivers `Compile()` as a standalone, fully
  tested function; nothing in `pkg/core` or `cmd/` changes.
- `WITH` and `OR` — neither exists in the current grammar (`pkg/core/types.go`/`parser.go`), so
  there is nothing to compile.
- `CREATE`/`SET`/`DELETE` — still parse (dead grammar kept from an earlier sub-project's decision)
  but the compiler returns a clear "read-only" error rather than attempting to compile them.
- Kindless-node "try every possible kind" expansion — the old Kubernetes engine's mechanism for
  this is deleted. A kindless node instead compiles to no `type` filter at all, which is a natural
  fit for Azure Resource Graph's schema-less `Resources` table.
- Full relationship coverage beyond the 6-entry table — notably `vm→disk` only covers
  `properties.storageProfile.osDisk`, not `dataDisks[]` (documented gap, not silently wrong: the
  relationship still compiles, it just won't join on data disks). Any node-kind pair without a
  table entry is a compile error, never a silent no-op.
- Streaming/pagination beyond a single `SKIP`+`LIMIT` window per query — no cursor/next-page
  support. (This bullet originally also said no changes to `CompiledQuery` would be needed for
  `SKIP` — that turned out to be wrong; see the RETURN compilation section below for what actually
  changed and why, discovered via this plan's own live-validation step.)
- Relationship label text (`:CONTAINS` etc.) and arrow direction (`->` vs `<-`) are both ignored at
  compile time — see Architecture below for why.
- `SubMatch` (a nested relationship pattern inside `WHERE`, e.g. `WHERE (v)-[:USES]->(:disk)`) — a
  direct consequence of the "exactly one relationship per `MatchClause`" constraint below: a
  `SubMatch` would need to introduce a second relationship join beyond the `MatchClause`'s own,
  which is exactly the multi-hop chaining this sub-project doesn't support. The compiler returns a
  clear "not yet supported" error for any `Filter` of type `"SubMatch"` rather than attempting it.

## Architecture

### Package layout and dependency direction

```
pkg/compiler/kql/
  compiler.go          # Compile() entry point, top-level clause dispatch
  match.go             # node-kind filters, relationship-table lookup and join generation
  relationships.go     # the 6-entry relationship table
  where.go             # WHERE/Filter -> KQL predicate compilation, temporal expressions
  return.go            # RETURN -> project/summarize/order by/take/skip compilation
  kqlstring.go          # KQL string-literal escaping (local to this package)
  *_test.go
```

`pkg/compiler/kql` imports `pkg/core` (for the AST types: `*Expression`, `*MatchClause`,
`*Filter`, `*ReturnClause`, etc.) and `pkg/provider` (for `Scope`, `CompiledQuery`). Neither
`pkg/core` nor `pkg/provider` imports `pkg/compiler/kql` — there is no cycle, and no change to
either package is needed for this sub-project.

```go
type ResourceTypeResolver interface {
    ResolveResourceType(ctx context.Context, kind string) (string, error)
}
```

This interface is deliberately narrow — `provider.Provider` (already the Tier 1 interface every
concrete provider implements) satisfies it structurally with no adapter. A caller (sub-project 5)
just passes its existing `provider.Provider` value straight through.

### Why the compiler doesn't live in `pkg/core` or `pkg/provider/azure`

- Putting it in `pkg/core` would make the cloud-agnostic core aware of a specific target dialect
  (KQL), which is backwards from the Tier 1/Tier 2 provider architecture — a hypothetical future
  SQL-based dialect (for an AWS/GCP provider with its own native query language) would need a
  parallel package anyway, and `pkg/core` would become a dumping ground for N dialect compilers.
- Putting it in `pkg/provider/azure` would couple query compilation to one specific provider
  implementation, when the natural boundary is "produces KQL" (a dialect), not "is the Azure
  provider" (a cloud). `pkg/compiler/kql` can be reused by a hypothetical second KQL-speaking
  provider without depending on `pkg/provider/azure` at all.
- A sibling top-level package (`pkg/compiler/kql`, alongside `pkg/core`, `pkg/provider`,
  `pkg/config`) keeps the dependency graph a simple DAG: `compiler/kql` depends on `core` and
  `provider`; nothing depends on `compiler/kql` until sub-project 5 wires it in.

## Components

### `Compile` — top-level dispatch

```go
func Compile(ctx context.Context, ast *core.Expression, scope provider.Scope, resolver ResourceTypeResolver) (provider.CompiledQuery, error) {
    // 1. Reject CREATE/SET/DELETE clauses immediately with a read-only error.
    // 2. Require exactly one MatchClause and one ReturnClause (the only supported
    //    top-level combination for a read-only compiler).
    // 3. Compile the MatchClause: node-kind filters + relationship joins -> a KQL
    //    "Resources | where ... | join ..." pipeline, tracking which pipeline stage
    //    corresponds to which MATCH variable name (needed so WHERE/RETURN can
    //    reference the right stage's columns).
    // 4. Compile the MatchClause's ExtraFilters (the WHERE clause) into "| where ..."
    //    stages appended after the relevant join.
    // 5. Compile the ReturnClause into "| project ..." / "| summarize ..." plus
    //    "| order by ...", and "| take N" for LIMIT -- but only when SKIP is absent.
    //    SKIP has no KQL-text form at all (see RETURN compilation below): when
    //    present, it and LIMIT both become CompiledQuery.Skip/Limit fields instead
    //    of KQL stages.
    // 6. Join every stage with " | " into the final Raw string.
    // 7. Return provider.CompiledQuery{Raw: <kql>, Scope: scope, Skip: <from step 5>,
    //    Limit: <from step 5, only when Skip is set>} -- scope is a pure passthrough,
    //    the compiler makes no decisions about it.
}
```

### Variable binding convention

KQL's `join` does not namespace columns by source the way a Cypher variable does — two joined
`Resources` rows both have `id`, `name`, `properties`, etc., and naively projecting both sides
produces silent collisions (KQL auto-suffixes the second occurrence, e.g. `name1`, which is not
something `RETURN v.name, n.name` can address predictably). To keep every AST variable resolvable
as a literal KQL property-access expression, each MATCH node compiles to a stage that packs its
entire resource row into **one dynamic-typed column named after the Cypher variable**, via KQL's
`pack_all()`:

```kql
Resources
| where type =~ '<canonical-type>'
| project <varName> = pack_all()
```

After this, `v.name`, `v.location`, `v.properties.osType` etc. — anywhere a `ReturnItem.JsonPath`
or `KeyValuePair.Key` uses the AST variable name as its root — compile to that exact literal KQL
expression, no name-mapping table needed. This is why `NodePattern.ResourceProperties.Name` (or
the auto-generated `_anonN` for a truly anonymous node) must be threaded through as the pipeline's
column name from the first stage onward, including through any relationship join.

Join stages (see below) need their own scratch columns for the join key itself (e.g. the
extracted NIC resource ID used to match a VM to its NIC) — these are named with a `__` prefix
(e.g. `__joinKey`) and dropped via `project-away` immediately after the join, before any
`WHERE`/`RETURN` stage runs, so they can never leak into a `RETURN *`-style projection or collide
with a real property name. `pack_all()` must run on a stage where only real resource
columns exist — before any scratch/join-key columns are added to that side of the pipeline — so
the packed object never picks up join scaffolding.

### Node-kind compilation (`match.go`)

Each `NodePattern.ResourceProperties`:
- `Kind != ""` → resolve via `resolver.ResolveResourceType(ctx, kind)`, emit
  `| where type =~ '<canonical-type>'` scoped to that variable's pipeline stage, then
  `| project <varName> = pack_all()` per the binding convention above.
- `Kind == ""` (kindless) → no `type` filter, but the `project <varName> = pack_all()` stage still
  runs — a kindless node is still a bound variable, just unconstrained by type.
- Inline `{prop: val}` properties on a node pattern compile the same way a `WHERE` condition would
  (see below) — Cypher allows both forms for the same thing — appended as `| where <varName>.<key> == ...`
  stages after the `pack_all()` projection, so they read the already-bound variable like any other filter.
- **Scope constraint (a necessary consequence of the 6-entry pairwise relationship table, not a
  new decision):** a `MatchClause` is only compilable if it has exactly one node with zero
  relationships, or exactly two nodes with exactly one relationship between them. Zero nodes,
  three or more nodes, or more than one relationship all produce the "unsupported query shape"
  error from `Compile`'s dispatch step — there is no multi-hop chain support beyond what a single
  relationship-table entry internally requires (the `aks→vnet` entry's two KQL joins are still one
  AST `Relationship`, not two).

### Relationship table (`relationships.go`)

```go
type relationshipRule struct {
    FromType   string // canonical Azure type of the pattern's left/right node (order-independent — see below)
    ToType     string // canonical Azure type of the other node
    Compile    func(fromAlias, toAlias string) string // returns the KQL join pipeline for this pair
}
```

Five of the six entries share one shape (filter FromType, optionally `mv-expand` an array
reference field, join against a filtered ToType) and are built through a small shared helper,
`joinRule(fromType, toType, refPath string, isArray bool) relationshipRule`. The sixth
(`aks→vnet`) is a genuine two-hop chain and gets its own `Compile` function reusing the same
subnet-ID-derivation logic as `subnet→vnet`. This is an intentional, narrow exception — the table
is not forced into a shape that doesn't fit it, but every entry still produces a complete,
self-contained KQL pipeline with no special-casing in `Compile` (the top-level dispatcher) itself.

```go
var relationshipTable = []relationshipRule{
    joinRule("Microsoft.Compute/virtualMachines", "Microsoft.Network/networkInterfaces",
        "properties.networkProfile.networkInterfaces", true),
    joinRule("Microsoft.Compute/virtualMachines", "Microsoft.Compute/disks",
        "properties.storageProfile.osDisk.managedDisk", false), // dataDisks[] not covered — documented gap
    joinRuleNested("Microsoft.Network/networkInterfaces", "Microsoft.Network/virtualNetworks/subnets",
        "properties.ipConfigurations", "properties.subnet.id"),
    joinRuleNested("Microsoft.Network/networkInterfaces", "Microsoft.Network/publicIPAddresses",
        "properties.ipConfigurations", "properties.publicIPAddress.id"),
    subnetToVnetRule, // derived from the subnet's own resource ID, not a property
    aksToVnetRule,    // two-hop: aks -> subnet (via vnetSubnetID) -> vnet (via subnet's own ID)
}
```

Lookup is **order-independent and label-independent**: given a `Relationship`'s two node kinds
(resolved to canonical types), the table is checked for a match in either position — matching
`(FromType, ToType)` or `(ToType, FromType)` — since relationship direction (`->` vs `<-`) is
ignored per the approved design decision. The relationship's `Kind` label text (e.g. `:CONTAINS`)
is not consulted at all — a pattern like `(v:vm)-[:CONTAINS]->(n:nic)` and
`(v:vm)-[:ANYTHING]->(n:nic)` compile identically, since a given resource-type pair has exactly
one real Azure reference to join on. **No matching entry for a given kind pair is a compile
error**, naming both kinds and listing the supported pairs.

**Exact KQL produced by each entry**, following the variable-binding convention above:
`fromVar`/`toVar` are the actual Cypher variable names from the query (e.g. `v`/`n` for
`(v:vm)-[:X]->(n:nic)`), substituted in by `Compile` — the relationship table itself only knows
canonical types, never variable names. Every scratch join-key column uses an explicit, distinct
name per side (`__fromKey`/`__toKey`, or more names when a rule needs more than one join) joined
via `on $left.__fromKey == $right.__toKey` rather than KQL's same-name-column join shorthand —
deliberately, so the compiler never has to guess whether Kusto merges or suffixes two
identically-named join-key columns (`__joinKey` vs `__joinKey1`): with distinct names on each
side, there is nothing to guess, and `project-away` can safely name exactly the columns that
exist. All scratch columns are dropped with `project-away` immediately after the join, before
control returns to WHERE/RETURN compilation, so only `fromVar` and `toVar` (each a `pack_all()`'d
resource object) remain visible.

vm→nic (`joinRule`, array):
```kql
Resources
| where type =~ 'Microsoft.Compute/virtualMachines'
| project <fromVar> = pack_all()
| mv-expand ref = <fromVar>.properties.networkProfile.networkInterfaces
| extend __fromKey = tostring(ref.id)
| join kind=inner (
    Resources
    | where type =~ 'Microsoft.Network/networkInterfaces'
    | project <toVar> = pack_all()
    | extend __toKey = tostring(<toVar>.id)
) on $left.__fromKey == $right.__toKey
| project-away __fromKey, __toKey, ref
```

vm→disk (`joinRule`, single value):
```kql
Resources
| where type =~ 'Microsoft.Compute/virtualMachines'
| project <fromVar> = pack_all()
| extend __fromKey = tostring(<fromVar>.properties.storageProfile.osDisk.managedDisk.id)
| join kind=inner (
    Resources
    | where type =~ 'Microsoft.Compute/disks'
    | project <toVar> = pack_all()
    | extend __toKey = tostring(<toVar>.id)
) on $left.__fromKey == $right.__toKey
| project-away __fromKey, __toKey
```

nic→subnet (`joinRuleNested` — array of ipConfigurations, ref field nested one level deeper):
```kql
Resources
| where type =~ 'Microsoft.Network/networkInterfaces'
| project <fromVar> = pack_all()
| mv-expand item = <fromVar>.properties.ipConfigurations
| extend __fromKey = tostring(item.properties.subnet.id)
| where isnotempty(__fromKey)
| join kind=inner (
    Resources
    | where type =~ 'Microsoft.Network/virtualNetworks/subnets'
    | project <toVar> = pack_all()
    | extend __toKey = tostring(<toVar>.id)
) on $left.__fromKey == $right.__toKey
| project-away __fromKey, __toKey, item
```

nic→publicip (`joinRuleNested`, same shape — not every NIC has a public IP, hence `isnotempty`):
```kql
Resources
| where type =~ 'Microsoft.Network/networkInterfaces'
| project <fromVar> = pack_all()
| mv-expand item = <fromVar>.properties.ipConfigurations
| extend __fromKey = tostring(item.properties.publicIPAddress.id)
| where isnotempty(__fromKey)
| join kind=inner (
    Resources
    | where type =~ 'Microsoft.Network/publicIPAddresses'
    | project <toVar> = pack_all()
    | extend __toKey = tostring(<toVar>.id)
) on $left.__fromKey == $right.__toKey
| project-away __fromKey, __toKey, item
```

subnet→vnet (`subnetToVnetRule` — a subnet's own resource ID is
`.../virtualNetworks/<vnet>/subnets/<subnet>`, so the vnet's ID is everything before `/subnets/`):
```kql
Resources
| where type =~ 'Microsoft.Network/virtualNetworks/subnets'
| project <fromVar> = pack_all()
| extend __fromKey = substring(tostring(<fromVar>.id), 0, indexof(tostring(<fromVar>.id), "/subnets/"))
| join kind=inner (
    Resources
    | where type =~ 'Microsoft.Network/virtualNetworks'
    | project <toVar> = pack_all()
    | extend __toKey = tostring(<toVar>.id)
) on $left.__fromKey == $right.__toKey
| project-away __fromKey, __toKey
```

aks→vnet (`aksToVnetRule` — two hops, reuses the subnet→vnet ID-derivation from above; the
intermediate subnet is never bound to a Cypher variable, it only carries derived join keys from
one join to the next — every one of its four scratch columns has its own distinct name, same
reasoning as above):
```kql
Resources
| where type =~ 'Microsoft.ContainerService/managedClusters'
| project <fromVar> = pack_all()
| mv-expand pool = <fromVar>.properties.agentPoolProfiles
| extend __aksSubnetKey = tostring(pool.vnetSubnetID)
| where isnotempty(__aksSubnetKey)
| join kind=inner (
    Resources
    | where type =~ 'Microsoft.Network/virtualNetworks/subnets'
    | extend __subnetKey2 = id, __subnetVnetKey = substring(id, 0, indexof(id, "/subnets/"))
    | project __subnetKey2, __subnetVnetKey
) on $left.__aksSubnetKey == $right.__subnetKey2
| join kind=inner (
    Resources
    | where type =~ 'Microsoft.Network/virtualNetworks'
    | project <toVar> = pack_all()
    | extend __toKey = tostring(<toVar>.id)
) on $left.__subnetVnetKey == $right.__toKey
| project-away __aksSubnetKey, __subnetKey2, __subnetVnetKey, __toKey, pool
```

These templates are the compiler's starting point, not a claim that every KQL detail (exact
column-collision suffixing behavior, `join` output shape) has been hand-verified against a live
Resource Graph endpoint — that verification is exactly what this plan's mandatory manual
validation step (see Testing) is for. If live testing during implementation finds a template
needs adjustment, fix it there; this document establishes the mechanism (pack_all() binding,
prefixed scratch join keys, cleanup before WHERE/RETURN), not a guarantee of zero syntax drift.

### WHERE compilation (`where.go`)

Each `KeyValuePair` → one KQL predicate:

| AST `Operator` | KQL |
|---|---|
| `EQUALS` | `==` |
| `NOT_EQUALS` | `!=` |
| `GREATER_THAN` | `>` |
| `LESS_THAN` | `<` |
| `GREATER_THAN_EQUALS` | `>=` |
| `LESS_THAN_EQUALS` | `<=` |
| `REGEX_COMPARE` | `matches regex` |
| `CONTAINS` | `contains` |

`KeyValuePair.Value` is `interface{}` and compiles by its runtime type: `string` → escaped KQL
string literal, `int`/`float64` → the number rendered literally, `bool` → `true`/`false`,
`*TemporalExpression` → see below. `nil` is a special case independent of the operator table
above: `EQUALS` + `nil` compiles to `isnull(<path>)`, `NOT_EQUALS` + `nil` compiles to
`isnotnull(<path>)`, and any other operator combined with a `nil` value is a compile error (`>
null` etc. has no sensible meaning).

`IsNegated` wraps the predicate in `not(...)`. Multiple `Filter`s in a `MatchClause.ExtraFilters`
(joined by comma or `AND` in the source query — both already flattened into the same slice by the
parser) compile to a chain of `| where ... | where ...` stages (KQL's `and` works too; either is
correct — the plan picks one and is consistent). String literal values are escaped via this
package's own `kqlStringLiteral` helper (same escaping approach as
`pkg/provider/azure/query.go`'s, but re-implemented locally rather than imported, since
`pkg/provider/azure` is not a dependency of this package by design).

`TemporalExpression` values compile to KQL's native idioms rather than a literal transliteration:
- `datetime("2026-01-01T00:00:00Z")` → `datetime(2026-01-01T00:00:00Z)`
- `duration("PT24H")` combined via `-`/`+` with a `datetime` → `ago(24h)`-style relative idioms
  where the left side of the comparison is "now" (the common case: "resources created in the last
  24 hours"), falling back to explicit `datetime(...) - timespan(...)` arithmetic when the
  expression isn't relative to now.

`SubMatch` filters (nested pattern inside `WHERE`, e.g. `WHERE (v)-[:USES]->(:disk)`) reuse the
same relationship-table + join machinery as a `MatchClause`'s own relationships — a `SubMatch` is
structurally just a relationship pattern that constrains an existing MATCH variable rather than
introducing new ones into `RETURN`.

### RETURN compilation (`return.go`)

- Plain `ReturnItem` (`JsonPath`, optional `Alias`) → `| project <alias-or-path> = <jsonpath>`.
- `Aggregate == "COUNT"` → `| summarize <alias, default "count"> = count()`.
- `Aggregate == "SUM"` → `| summarize <alias, default "sum"> = sum(<jsonpath>)`.
- `OrderBy` → `| order by <field> asc|desc`.
- `Limit` (non-nil), when `Skip` is nil → `| take <limit>`.
- `Skip` (non-nil) → **not** expressed in KQL text at all. Live validation during this plan's
  final task found Azure Resource Graph has no in-query `SKIP`: it is purely an API-level control
  (`QueryRequestOptions.Skip`, an `*int32` on the request), and per Microsoft's own docs, "If
  `limit` or `take` are used in the query, `skip` is ignored" — so a KQL-text approach was never
  going to work, not even with different syntax than the `serialize`/`row_number()` attempt this
  plan originally shipped (which Resource Graph's restricted KQL dialect rejects outright:
  `serialize` isn't in Resource Graph's supported-operator list at all). The fix: `CompiledQuery`
  (`pkg/provider/interface.go`) gains two new fields, `Skip *int` and `Limit *int`, carrying
  pagination as data alongside `Raw` instead of inside it. When `ReturnClause.Skip` is set,
  `compileReturnClause` populates these fields instead of emitting `take`/`serialize` KQL stages
  (and `ReturnClause.Limit`, if also set, moves to `CompiledQuery.Limit` too, since Resource
  Graph's "skip is ignored when a KQL take/limit is present" rule means both must travel the same
  way once either does). The Azure provider's `NativeQuery` (`pkg/provider/azure/query.go`) maps
  `CompiledQuery.Skip`/`Limit` onto `armresourcegraph.QueryRequestOptions.Skip`/`Top` (the SDK's
  own field, `*int32` — note the Azure SDK calls it `Top`, but `CompiledQuery` deliberately keeps
  the cloud-agnostic name `Limit` matching the rest of this codebase's vocabulary; the KQL-specific
  name only appears at the Azure-provider translation boundary). This was NOT anticipated in the
  original Non-Goals (which claimed no `CompiledQuery` changes would be needed) — it's a real,
  necessary correction discovered by this plan's own mandatory live-validation step, exactly the
  class of bug that step exists to catch.

## Data Flow

1. Caller (in sub-project 5) parses query text via `pkg/core`'s existing lexer/parser into
   `*core.Expression` — unchanged, this sub-project touches no parsing code.
2. Caller resolves scope (`pkg/config`'s `ResolveScope`, from sub-project 1) into a
   `provider.Scope`.
3. Caller calls `kql.Compile(ast, scope, provider)` — `provider` (the already-constructed
   `provider.Provider`) satisfies `ResourceTypeResolver` with no wrapping needed.
4. `Compile` walks the AST exactly as described in Components above, producing one
   `provider.CompiledQuery`.
5. Caller passes the result to `provider.(provider.NativeGraphQuerier).NativeQuery(ctx, compiled)`
   (Azure provider, from sub-project 3) to get a `provider.QueryResult`.

Steps 1, 2, and 5 above are all sub-project 5's responsibility, described here only for context —
this sub-project delivers step 3/4 as a standalone, tested unit.

## Error Handling

| Condition | Behavior |
|---|---|
| `CREATE`/`SET`/`DELETE` clause present | Clear "CypherCloud is read-only" error, naming the clause type |
| Anything other than exactly one `MatchClause` + one `ReturnClause` | Clear "unsupported query shape" error |
| `ResolveResourceType` fails for a node's `Kind` | Propagated as-is (already has a clear message) |
| Relationship pattern's node-kind pair has no table entry | Clear error naming both kinds and listing supported pairs |
| Anything structurally unexpected in the AST (should be unreachable given the parser's grammar) | Clear internal error, never a silent wrong compile |

## Testing

**Unit tests (no network):** a fake `ResourceTypeResolver` (mirroring the pattern already used in
`pkg/provider/azure`'s tests) drives exact-string assertions on the compiled KQL for: a single
kinded `MATCH`, a kindless `MATCH`, each of the 6 relationship-table entries compiling to their
expected join shape, an unmatched relationship-kind pair (error), every `WHERE` operator
individually and combined, negation, a temporal expression, string-literal escaping (quotes and
backslashes), plain projection, aliasing, `COUNT`/`SUM`, `ORDER BY`, `LIMIT`, `SKIP`+`LIMIT`
together, and `CREATE`/`SET`/`DELETE` each producing the read-only error.

**Manual validation against the real Azure subscription:** a plan step (not part of `go test`)
takes 3-4 representative compiled queries — a simple kinded `MATCH`+`WHERE`+`RETURN`, one
exercising a relationship join, one with `COUNT`/`SUM`, one with `SKIP`+`LIMIT` — and runs each
through the already-built Azure provider's `NativeQuery` against the real subscription, confirming
the generated KQL is not just plausible-looking but actually syntactically valid and executes
successfully. This catches the class of bug unit tests structurally cannot: a KQL string that
looks right but Azure's KQL parser rejects.

This ceiling ("3-4 representative queries") turned out to be thin in practice: it let two real
bugs through to a commit before the final whole-branch review flagged the gap and a follow-up live
pass caught them (see the SKIP and ORDER BY/SUM corrections above). The final review also raised
two further suspicions — that `WHERE`'s other operators (`CONTAINS`, `REGEX_COMPARE`, relational
comparisons, temporal `ago()`) might need the same dynamic-type casting `ORDER BY`/`SUM` needed,
and that `NativeQuery`'s `ResultTruncated` check might false-positive on every query this compiler
produces (since its output always has `take`/dynamic columns, two of the documented triggers for
that flag). Both were checked live and found NOT to be bugs: every `WHERE` operator (all 8, plus
both temporal shapes) succeeded against real dynamic-typed data with no casting needed — Kusto's
`where` clause does implicit dynamic-to-scalar coercion where `order by`/`sum()` do not — and
`ResultTruncated` behaves correctly: a query with an explicit `take N` below the true total
returns cleanly (verified with `take 999` against 5,577+ real matching resources), while a query
with no limit that exceeds ARG's ~1000-row cap correctly errors, exactly as sub-project 3 designed
it to. Recorded here so a future reader doesn't re-open either question from scratch.

Known, deliberately-unaddressed gaps surfaced by this same live-testing round, narrow enough not to
warrant a fix but real enough to be worth stating explicitly:
- `ORDER BY` can now only reference a field that also appears in `RETURN` — a direct, unavoidable
  consequence of the KQL `project`/`summarize` stage renaming columns before `order by` runs (see
  the RETURN compilation section's `outputAlias` mechanism). `RETURN v.name ORDER BY v.location` is
  valid Cypher but is now a clear compile error rather than a silent wrong result.
- `SKIP`+`LIMIT` paging has no row-order guarantee unless the query also has an `ORDER BY` —
  matching both Azure Resource Graph's and Cypher's own documented behavior, not a defect of this
  compiler, but worth knowing before relying on stable pagination.
- A relationship pattern with a kindless endpoint (e.g. `(v:vm)-[:X]->(n)`) produces an unhelpful
  "unrecognized resource kind \"\"" error rather than a clear "relationship endpoints must specify
  a kind" message — kindless nodes are only fully supported for the single-node `MATCH` case.
- Neither `WHERE` nor `RETURN` currently verify that a JsonPath's root variable is actually bound
  by the `MATCH` clause (e.g. `MATCH (v:vm) RETURN x.name` compiles cleanly and only fails when
  Azure rejects the resulting KQL) — a real gap, but one that still fails loudly (a remote 400) 
  rather than silently, so it was not treated as blocking.
