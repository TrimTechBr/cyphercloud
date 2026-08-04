# Azure Provider — Design

## Context

This is the third sub-project of the CypherCloud rewrite. The first two built the cloud-agnostic
`Provider` interface (`Provider` Tier 1 + `NativeGraphQuerier` Tier 2) and `Config` system, then
removed all Kubernetes-specific code and renamed the project. This sub-project implements the
first real cloud provider: Azure, backed by Azure Resource Graph (ARG) for queries and Azure's
Subscriptions API for scope discovery.

The full CypherCloud rewrite is sequenced as five sub-projects:
1. Provider interface & Config (done)
2. Remove Kubernetes provider (done)
3. **Azure provider (this document)**
4. AST→KQL compiler (the real Tier 2 execution path — produces the `CompiledQuery.Raw` string
   this sub-project's `NativeQuery` consumes)
5. CLI wiring (`--cloud` flag, wiring this provider into `cmd/cyphercloud`'s `newProvider()` stub)

A real Azure subscription is available for manual validation (`az login` already done,
confirmed via `az account show`), in addition to the automated unit test suite.

## Goals

- A new `pkg/provider/azure` package implementing `provider.Provider` (Tier 1: `ResolveResourceType`,
  `ListResources`, `ListScopes`) and `provider.NativeGraphQuerier` (Tier 2: `NativeQuery`).
- Authentication via `azidentity.NewDefaultAzureCredential` — the SDK's own credential chain
  (environment variables → workload identity → managed identity → Azure CLI), not a hand-rolled
  precedence chain.
- `NativeQuery` and `ListResources` both execute through Azure Resource Graph — one client, one
  code path, since ARG can answer both "run this exact KQL" and "list resources of type X."
- `ListScopes` discovers accessible subscriptions via the Subscriptions API, mapped to the
  generic `provider.ScopeInfo` shape.
- `ResolveResourceType` supports common short aliases (`vm`, `storage`, `vnet`, etc.) in addition
  to accepting a canonical Azure resource type directly.
- Fully unit-testable without network access: the two Azure SDK clients this package uses are
  wrapped behind small package-local interfaces so tests inject fakes.

## Non-Goals

- The AST→KQL compiler itself (sub-project 4) — this package only *executes* an already-compiled
  KQL string via `CompiledQuery.Raw`; it does not generate KQL from a parsed query.
- Wiring this provider into the CLI (sub-project 5) — `cmd/cyphercloud`'s `newProvider()` stub is
  untouched by this sub-project.
- Mutation of any kind (no create/update/delete) — consistent with the whole project.
- Exhaustive resource-type alias coverage — the alias table covers common cases; anything absent
  can be queried by its full canonical type name, which this design already accepts.
- Multi-tenant support — deferred per the original Provider/Config design (no `TenantID` field
  exists on `ProfileConfig` yet); `DefaultAzureCredential` resolves within whatever tenant the
  ambient credential (CLI login, managed identity, etc.) belongs to.

## Architecture

### Package layout

```
pkg/provider/azure/
  provider.go        # Provider struct, New(), interface assertions
  client.go           # resourceGraphClient, subscriptionsClient interfaces + the real adapter
  scopes.go           # ListScopes
  resourcetypes.go     # ResolveResourceType + the alias table
  query.go             # NativeQuery, ListResources, KQL helpers
  *_test.go            # one test file per production file, fakes for both client interfaces
```

### Authentication

```go
func New() (*Provider, error) {
    cred, err := azidentity.NewDefaultAzureCredential(nil)
    if err != nil {
        return nil, fmt.Errorf("resolving Azure credential: %w", err)
    }
    rgClient, err := armresourcegraph.NewClient(cred, nil)
    if err != nil {
        return nil, fmt.Errorf("creating Resource Graph client: %w", err)
    }
    subClient, err := armsubscription.NewSubscriptionsClient(cred, nil)
    if err != nil {
        return nil, fmt.Errorf("creating Subscriptions client: %w", err)
    }
    return &Provider{
        resourceGraph: rgClient,
        subscriptions: &subscriptionsClientAdapter{client: subClient},
    }, nil
}
```

`armresourcegraph.Client` satisfies `resourceGraphClient` structurally (no adapter needed — its
`Resources` method already matches). `armsubscription.SubscriptionsClient` does not directly
satisfy `subscriptionsClient` (its `NewListPager` returns a pager, not a plain slice), so
`subscriptionsClientAdapter` wraps it and drains the pager internally — keeping the *interface*
simple (one synchronous call) even though the real implementation paginates.

Note on package naming: the Subscriptions client lives in the singular-named package
`github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/subscription/armsubscription` (confirmed
against the SDK's published docs) — easy to mistype as the plural `armsubscriptions`, which does
not exist. The exported type itself is still named `SubscriptionsClient` (plural), constructed via
`armsubscription.NewSubscriptionsClient(cred, nil)`, not `armsubscription.NewClient(...)`.

### Testable client interfaces

```go
type resourceGraphClient interface {
    Resources(ctx context.Context, query armresourcegraph.QueryRequest, options *armresourcegraph.ClientResourcesOptions) (armresourcegraph.ClientResourcesResponse, error)
}

type subscriptionsClient interface {
    ListSubscriptions(ctx context.Context) ([]*armsubscription.Subscription, error)
}

type subscriptionsClientAdapter struct {
    client *armsubscription.SubscriptionsClient
}

func (a *subscriptionsClientAdapter) ListSubscriptions(ctx context.Context) ([]*armsubscription.Subscription, error) {
    var subs []*armsubscription.Subscription
    pager := a.client.NewListPager(nil)
    for pager.More() {
        page, err := pager.NextPage(ctx)
        if err != nil {
            return nil, fmt.Errorf("listing subscriptions: %w", err)
        }
        subs = append(subs, page.Value...)
    }
    return subs, nil
}
```

### `ListScopes`

```go
func (p *Provider) ListScopes(ctx context.Context) ([]provider.ScopeInfo, error) {
    subs, err := p.subscriptions.ListSubscriptions(ctx)
    if err != nil {
        return nil, fmt.Errorf("listing Azure subscriptions: %w", err)
    }
    scopes := make([]provider.ScopeInfo, 0, len(subs))
    for _, s := range subs {
        if s.SubscriptionID == nil {
            continue
        }
        id := *s.SubscriptionID
        name := id
        if s.DisplayName != nil {
            name = *s.DisplayName
        }
        scopes = append(scopes, provider.ScopeInfo{ID: id, DisplayName: name})
    }
    return scopes, nil
}
```

### `ResolveResourceType`

```go
var resourceTypeAliases = map[string]string{
    "vm": "Microsoft.Compute/virtualMachines",
    "vms": "Microsoft.Compute/virtualMachines",
    "disk": "Microsoft.Compute/disks",
    "storage": "Microsoft.Storage/storageAccounts",
    "storageaccount": "Microsoft.Storage/storageAccounts",
    "vnet": "Microsoft.Network/virtualNetworks",
    "subnet": "Microsoft.Network/virtualNetworks/subnets",
    "nsg": "Microsoft.Network/networkSecurityGroups",
    "publicip": "Microsoft.Network/publicIPAddresses",
    "loadbalancer": "Microsoft.Network/loadBalancers",
    "nic": "Microsoft.Network/networkInterfaces",
    "aks": "Microsoft.ContainerService/managedClusters",
    "sql": "Microsoft.Sql/servers",
    "sqldb": "Microsoft.Sql/servers/databases",
    "cosmosdb": "Microsoft.DocumentDB/databaseAccounts",
    "keyvault": "Microsoft.KeyVault/vaults",
    "appservice": "Microsoft.Web/sites",
    "webapp": "Microsoft.Web/sites",
    "functionapp": "Microsoft.Web/sites",
    "resourcegroup": "Microsoft.Resources/subscriptions/resourceGroups",
    "rg": "Microsoft.Resources/subscriptions/resourceGroups",
    "acr": "Microsoft.ContainerRegistry/registries",
    "appinsights": "Microsoft.Insights/components",
    "logworkspace": "Microsoft.OperationalInsights/workspaces",
    "redis": "Microsoft.Cache/Redis",
    "servicebus": "Microsoft.ServiceBus/namespaces",
    "eventhub": "Microsoft.EventHub/namespaces",
    "apim": "Microsoft.ApiManagement/service",
    "cdn": "Microsoft.Cdn/profiles",
    "trafficmanager": "Microsoft.Network/trafficManagerProfiles",
    "appgateway": "Microsoft.Network/applicationGateways",
    "managedidentity": "Microsoft.ManagedIdentity/userAssignedIdentities",
}

func (p *Provider) ResolveResourceType(ctx context.Context, kind string) (string, error) {
    lower := strings.ToLower(kind)
    if canonical, ok := resourceTypeAliases[lower]; ok {
        return canonical, nil
    }
    for _, canonical := range resourceTypeAliases {
        if strings.EqualFold(canonical, kind) {
            return canonical, nil
        }
    }
    if strings.Contains(kind, "/") {
        return kind, nil // not in the alias table, but already looks canonical (Namespace/type)
    }
    return "", fmt.Errorf("unrecognized resource kind %q — use a known alias or the full Azure resource type (e.g. \"Microsoft.Compute/virtualMachines\")", kind)
}
```

### `NativeQuery` and `ListResources`

```go
func (p *Provider) NativeQuery(ctx context.Context, query provider.CompiledQuery) (provider.QueryResult, error) {
    if len(query.Scope.Contexts) == 0 {
        return provider.QueryResult{}, fmt.Errorf("no subscriptions in scope for this query")
    }
    subs := make([]*string, len(query.Scope.Contexts))
    for i := range query.Scope.Contexts {
        subs[i] = &query.Scope.Contexts[i]
    }
    resp, err := p.resourceGraph.Resources(ctx, armresourcegraph.QueryRequest{
        Query:         &query.Raw,
        Subscriptions: subs,
    }, nil)
    if err != nil {
        return provider.QueryResult{}, fmt.Errorf("querying Azure Resource Graph: %w", err)
    }
    rows, err := toRows(resp.Data)
    if err != nil {
        return provider.QueryResult{}, fmt.Errorf("parsing Resource Graph response: %w", err)
    }
    return provider.QueryResult{Rows: rows}, nil
}

func (p *Provider) ListResources(ctx context.Context, resourceType string, scope provider.Scope) ([]provider.ResourceRef, error) {
    kql := fmt.Sprintf("Resources | where type =~ %s", kqlStringLiteral(resourceType))
    result, err := p.NativeQuery(ctx, provider.CompiledQuery{Raw: kql, Scope: scope})
    if err != nil {
        return nil, err
    }
    refs := make([]provider.ResourceRef, 0, len(result.Rows))
    for _, row := range result.Rows {
        data, err := json.Marshal(row)
        if err != nil {
            return nil, fmt.Errorf("re-encoding resource row: %w", err)
        }
        refs = append(refs, provider.ResourceRef{Type: resourceType, Data: data})
    }
    return refs, nil
}

// kqlStringLiteral escapes a value for safe embedding in a KQL string literal. Even
// though resourceType currently only reaches this function via ResolveResourceType
// (which validates against a known table or requires a "/"), this is a trust-boundary
// crossing (Go string -> query text) and is escaped defensively rather than assumed safe.
func kqlStringLiteral(s string) string {
    return "'" + strings.ReplaceAll(s, "'", "\\'") + "'"
}

// toRows normalizes ARG's Data field (an []interface{} of map[string]interface{} rows,
// for the default ObjectArray result format) into the generic Rows shape.
func toRows(data any) ([]map[string]any, error) {
    raw, ok := data.([]any)
    if !ok {
        return nil, fmt.Errorf("unexpected Resource Graph response shape: %T", data)
    }
    rows := make([]map[string]any, 0, len(raw))
    for _, item := range raw {
        row, ok := item.(map[string]any)
        if !ok {
            return nil, fmt.Errorf("unexpected Resource Graph row shape: %T", item)
        }
        rows = append(rows, row)
    }
    return rows, nil
}
```

## Data Flow

1. `New()` resolves a credential via `DefaultAzureCredential`, constructs both SDK clients, wraps
   them in `*Provider`.
2. A caller (the CLI, in sub-project 5) calls `ListScopes(ctx)` once per session and caches the
   result.
3. A compiled query (`CompiledQuery{Raw, Scope}`, produced by sub-project 4's compiler) is passed
   to `NativeQuery` — one ARG call carries every subscription in scope, joined natively.
4. `ListResources` exists to satisfy the `Provider` interface; it has no independent logic — it
   builds a single-type KQL filter and delegates to `NativeQuery`.

## Error Handling

| Condition | Behavior |
|---|---|
| Credential resolution fails | Clear error at `New()`, before any network call |
| ARG/Subscriptions API call fails | Wrapped with context (`fmt.Errorf("...: %w", err)`), never swallowed |
| `NativeQuery` called with empty `Scope.Contexts` | Explicit error, not a confusing ARG-side failure |
| `ResolveResourceType` finds no match | Error naming what was typed and the expected canonical format |
| ARG response isn't the expected shape | Clear error identifying the actual type found, not a panic |

## Testing

**Unit tests (no network):** fakes of `resourceGraphClient` and `subscriptionsClient` cover:
`NativeQuery` success, API error, and malformed-response paths; `ListResources` builds the
correct KQL and re-encodes rows; `ListScopes` maps subscriptions correctly, including a nil
`DisplayName` falling back to the ID; `ResolveResourceType` alias hits, canonical-type
passthrough (both case variants), a raw type containing `/`, and the not-found error.

**Manual validation against the real subscription:** a plan step (not part of `go test`, so CI
never depends on live credentials) constructs a real `Provider` via `New()`, calls `ListScopes`
against the actual account, and runs a trivial `NativeQuery` (`"Resources | limit 1"`) to confirm
end-to-end connectivity before this sub-project is considered done.
