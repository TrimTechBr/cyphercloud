# Provider Interface & Config System — Design

## Context

This repo is a fork of [cyphernetes](https://github.com/AvitalTamir/cyphernetes) (Apache 2.0),
being rewritten as **CypherCloud**: a read-only, Cypher-like query and graph-visualization tool
for cloud resources, starting with Azure and designed to extend to AWS and GCP later without
rework. Mutation support (CREATE/SET/DELETE, the Kubernetes operator) is out of scope for this
project entirely.

This spec covers the foundational sub-project: the `Provider` interface and the `Config` system.
Everything else (the Azure provider implementation, removal of the Kubernetes-specific code, the
AST→KQL compiler, CLI wiring) is follow-on work that builds on this contract.

## Goals

- A `Provider` interface that is genuinely cloud-agnostic, not modeled after Kubernetes API
  conventions the way the current interface is (`GroupVersionResource`, `namespace`, `labelSelector`).
- A capability-based design so a cloud with a native cross-resource query engine (Azure Resource
  Graph / KQL) gets a fast path, while a cloud without one can still implement the contract via a
  generic fallback — without either cloud blocking the other from being added.
- A `Config` system that resolves "which cloud, which profile, which scope" from flags, env vars,
  and config files, with dynamic discovery of available scopes (subscriptions/accounts/projects)
  instead of requiring the user to hand-maintain a list.
- Query-time scope selection that supports relationships crossing Azure subscription boundaries in
  a single query, since Azure resources commonly reference resources in other subscriptions within
  the same tenant.

## Non-Goals

- Multi-tenant support (deferred to when multi-cloud work begins).
- Multi-cloud-in-one-query (deferred; each session is bound to one cloud, selected via `--cloud`).
- The generic Tier 1 fallback execution engine (relationship matching without a native query
  engine) — only needed once a second cloud without native query capability is added.
- Any mutation capability.
- The actual Azure provider implementation, the AST→KQL compiler, and removal of the existing
  Kubernetes-specific code — these are separate sub-projects.

## Architecture

### Provider interface (`pkg/provider/interface.go`)

Two tiers, so a cloud without a native cross-resource query engine can still be added later without
redesigning the contract:

```go
package provider

import "encoding/json"

// ResourceRef is a single resource as returned by a cloud, in its native JSON shape.
type ResourceRef struct {
    Type string          // canonical resource type, e.g. "Microsoft.Compute/virtualMachines"
    Data json.RawMessage
}

// ScopeInfo describes one queryable scope within a cloud (an Azure subscription, an AWS
// account, a GCP project).
type ScopeInfo struct {
    ID          string
    DisplayName string
}

// Scope is the resolved set of scopes a query executes against.
type Scope struct {
    Contexts []string // resolved scope IDs
}

// Provider is the Tier 1 contract. Every cloud implementation must satisfy this, whether or
// not it also has a native query engine.
type Provider interface {
    // ResolveResourceType maps a user-typed kind (e.g. "vm") to the cloud's canonical resource
    // type string.
    ResolveResourceType(kind string) (string, error)

    // ListResources is the generic fallback path: fetch resources of a type within a scope.
    ListResources(resourceType string, scope Scope) ([]ResourceRef, error)

    // ListScopes discovers the scopes (subscriptions/accounts/projects) the active credential
    // can access. Used to resolve `IN` clauses and to build the default scope when a query
    // does not specify one.
    ListScopes() ([]ScopeInfo, error)
}

// NativeGraphQuerier is the Tier 2, optional capability. A provider implements this only if
// the cloud has a query engine capable of joining across resource types and across scopes in
// a single call (Azure Resource Graph does; AWS and GCP currently do not).
type NativeGraphQuerier interface {
    NativeQuery(query CompiledQuery) (QueryResult, error)
}

type CompiledQuery struct {
    Raw   string // compiled query text (e.g. KQL), produced by the AST→query compiler
    Scope Scope
}

type QueryResult struct {
    Rows []map[string]any
}
```

The execution engine checks for the optional capability at runtime:

```go
if nq, ok := activeProvider.(provider.NativeGraphQuerier); ok {
    result, err := nq.NativeQuery(compiled)
    // ...
} else {
    return nil, errors.New("provider has no native query support yet")
}
```

The `else` branch returning an explicit "not yet implemented" error, rather than a generic
fallback engine, is intentional — see Non-Goals.

**Migration note:** replacing `pkg/provider/interface.go` with this contract breaks compilation of
`pkg/provider/apiserver/` (the Kubernetes implementation) and everything that depends on the old
interface's methods. This is expected and accepted — that package is being removed as part of this
project, not maintained going forward. The tree will not compile again until the follow-on
sub-project (removing the Kubernetes-specific code and adding the Azure provider) lands. This
sequencing is a decision for the implementation plan, not this spec.

### Config (`pkg/config/config.go`)

```go
package config

type Config struct {
    Current string                 `yaml:"current"` // "azure/prod"
    Clouds  map[string]CloudConfig `yaml:"clouds"`
}

type CloudConfig struct {
    DefaultProfile string                   `yaml:"default_profile"`
    Profiles       map[string]ProfileConfig `yaml:"profiles"`
}

type ProfileConfig struct {
    // SubscriptionFilter restricts scope discovery to these IDs. Empty means "discover
    // everything the active credential can access" — the common case.
    SubscriptionFilter []string `yaml:"subscription_filter,omitempty"`
}
```

Deliberately thin: the config's job is *which cloud/profile is active* and an optional safety
filter, not a catalog of subscriptions. Subscription names come from the cloud itself (Azure
already assigns each subscription a display name), via `Provider.ListScopes()`.

### Resolution precedence

For `{cloud, profile}`:

```
1. --cloud / --profile flags
2. CYPHERCLOUD_CLOUD / CYPHERCLOUD_PROFILE env vars
3. ./.cyphercloud/config  (current field)
4. ~/.cyphercloud/config  (current field)
5. error — no cloud configured
```

## Data Flow

1. CLI starts → resolve `{cloud, profile}` per the precedence above.
2. Load the resolved `ProfileConfig`; instantiate the matching provider package
   (`pkg/provider/azure`, later `aws`/`gcp`) with a credential from that cloud's auth chain.
3. On first need in the session, call `provider.ListScopes()`; cache the result for the process
   lifetime. If `SubscriptionFilter` is set, intersect it with the discovered list.
4. Parse the query. If it has an `IN name1, name2` clause, resolve each name against the
   (possibly filtered) discovered scope list by `DisplayName`, falling back to treating the token
   as a raw ID if it doesn't match any display name. If it has no `IN` clause, the scope is every
   entry in the (possibly filtered) discovered list.
5. Compile the AST into a `CompiledQuery{Raw: <kql>, Scope: <resolved>}`. The whole resolved scope
   list travels with a single compiled query — there is no per-scope fan-out for providers with
   native query support, since Azure Resource Graph accepts a subscription list in one call and
   joins across them natively. This is what makes relationships that cross subscription boundaries
   work in a single query.
6. Call `provider.(NativeGraphQuerier).NativeQuery(compiledQuery)`.

## Error Handling

| Condition | Behavior |
|---|---|
| No cloud configured | `"nenhuma cloud configurada — use --cloud ou rode 'cyphercloud config set-cloud azure'"` |
| Credential chain exhausted | Propagate the underlying SDK error; suggest `az login` (Azure) |
| `ListScopes()` fails | Clear error, query does not proceed |
| `IN` references an unknown name | Error listing the names that *were* discovered (truncated if long) |
| `--cloud` names an unregistered cloud | `"cloud 'aws' ainda não suportada"` — never a nil-pointer panic |
| Provider lacks `NativeGraphQuerier` | `"provider sem suporte a query nativa ainda"` |
| Malformed config YAML | Error includes file path (and line, if the parser provides one) |

## Testing

All of this is testable without a real cloud call:

- `pkg/config`: precedence resolution (flag/env/local file/global file), valid and malformed YAML,
  missing file.
- `pkg/provider`: a fake implementation exercises the interface as a compile-time contract check
  and is reused by later engine tests.
- Scope resolution (`IN` matching against a fake `ListScopes()`, `SubscriptionFilter`
  intersection): pure unit tests with canned data.

No integration/e2e tests in this sub-project — those need a real provider implementation, which is
separate follow-on work.
