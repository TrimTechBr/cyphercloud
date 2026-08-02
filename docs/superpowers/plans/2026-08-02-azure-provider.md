# Azure Provider Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Implement `pkg/provider/azure`, a new package satisfying both `provider.Provider` (Tier 1) and `provider.NativeGraphQuerier` (Tier 2), backed by Azure Resource Graph for queries and the Subscriptions API for scope discovery.

**Architecture:** One `Provider` struct wrapping two Azure SDK clients behind small package-local interfaces (`resourceGraphClient`, `subscriptionsClient`) so every behavior except SDK-client construction itself is unit-testable with fakes, no network required. `NativeQuery` is the single code path that talks to Azure; `ListResources` is a thin KQL-building wrapper around it.

**Tech Stack:** Go 1.25 (see Global Constraints — bumped from 1.24 during Task 1), Azure SDK for Go (`azidentity`, `armresourcegraph`, `armsubscription`).

## Global Constraints

- Go module: `github.com/TrimTechBr/cyphercloud` (go 1.25.0 as of Task 1 — `azidentity@latest` requires it; bumped from the plan's original 1.24.0 baseline, verified safe against the installed go1.26.5 toolchain) — all new files use this import prefix.
- Azure SDK import paths (verified against the SDK's published docs — do not substitute plausible-looking alternatives):
  - `github.com/Azure/azure-sdk-for-go/sdk/azidentity`
  - `github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/resourcegraph/armresourcegraph` (client type `Client`, constructor `NewClient(cred, options)`, query method `Resources(ctx, QueryRequest, *ClientResourcesOptions) (ClientResourcesResponse, error)`)
  - `github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/subscription/armsubscription` — **singular** "subscription" in the path; the package name is `armsubscription`, not `armsubscriptions`. Client type is `SubscriptionsClient` (plural), constructor is `NewSubscriptionsClient(cred, options)`.
- No mutation of any Azure resource anywhere in this package — read-only, consistent with the whole project.
- Authentication exclusively via `azidentity.NewDefaultAzureCredential(nil)` — never a hand-rolled credential precedence chain.
- Every behavior except real SDK-client wiring in `New()` must be unit-testable without network access, via the fakes built in Task 1.
- This package does not generate KQL from a parsed AST (that's a separate, later sub-project) — `NativeQuery` only executes an already-compiled `CompiledQuery.Raw` string.
- This package is not wired into the CLI in this plan — `cmd/cyphercloud`'s `newProvider()` stub is untouched.

---

## File Structure

```
pkg/provider/azure/
  provider.go          # Provider struct, New(), interface assertions
  client.go            # resourceGraphClient, subscriptionsClient interfaces + real adapter
  resourcetypes.go     # ResolveResourceType + the alias table
  scopes.go            # ListScopes
  query.go             # NativeQuery, ListResources, KQL helpers
  fakes_test.go        # fakeResourceGraphClient, fakeSubscriptionsClient (shared by all *_test.go)
  provider_test.go     # New() test
  resourcetypes_test.go
  scopes_test.go
  query_test.go
```

Every Bash command below must be run with Go on PATH — this environment does not have it there by default:

```bash
export PATH="/c/Program Files/Go/bin:$PATH"
```

---

## Task 1: Package scaffolding — Provider struct, client interfaces, real adapter, test fakes

**Files:**
- Modify: `go.mod`, `go.sum` (via `go get`)
- Create: `pkg/provider/azure/provider.go`
- Create: `pkg/provider/azure/client.go`
- Create: `pkg/provider/azure/fakes_test.go`
- Create: `pkg/provider/azure/provider_test.go`

**Interfaces:**
- Consumes: `provider.Provider`, `provider.NativeGraphQuerier` from `pkg/provider/interface.go` (already exists, do not modify).
- Produces (used by every later task):
  - `type Provider struct { resourceGraph resourceGraphClient; subscriptions subscriptionsClient }`
  - `func New() (*Provider, error)`
  - `type resourceGraphClient interface { Resources(ctx context.Context, query armresourcegraph.QueryRequest, options *armresourcegraph.ClientResourcesOptions) (armresourcegraph.ClientResourcesResponse, error) }`
  - `type subscriptionsClient interface { ListSubscriptions(ctx context.Context) ([]*armsubscription.Subscription, error) }`
  - `type fakeResourceGraphClient struct { resp armresourcegraph.ClientResourcesResponse; err error; lastQuery armresourcegraph.QueryRequest }` implementing `resourceGraphClient`
  - `type fakeSubscriptionsClient struct { subs []*armsubscription.Subscription; err error }` implementing `subscriptionsClient`

- [ ] **Step 1: Add the Azure SDK dependencies**

Run:
```bash
export PATH="/c/Program Files/Go/bin:$PATH"
go get github.com/Azure/azure-sdk-for-go/sdk/azidentity@latest
go get github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/resourcegraph/armresourcegraph@latest
go get github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/subscription/armsubscription@latest
go mod tidy
```
Expected: `go.mod` gains three new direct `require` entries (plus transitive `azcore`/`internal`/MSAL/JWT entries) and its `go` directive moves from `1.24.0` to `1.25.0` (`azidentity` requires it — see Global Constraints). `go mod tidy` also prunes this repo's pre-existing, already-dead Kubernetes-era dependencies (k8s.io/*, sigs.k8s.io/controller-runtime, onsi/ginkgo, onsi/gomega, google/gnostic, gobwas/glob, and others) — leftovers from before the `remove-kubernetes-provider` sub-project that nobody had run `go mod tidy` against since. This is a much larger `go.sum` diff than "three new entries" suggests; verify via `grep` that nothing in the repo still imports the pruned packages before trusting it, same as Task 1's implementer did.

- [ ] **Step 2: Write the failing test**

Create `pkg/provider/azure/provider_test.go`:

```go
package azure

import "testing"

func TestNew_ReturnsUsableProvider(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatalf("New() returned error: %v", err)
	}
	if p == nil {
		t.Fatal("New() returned nil provider")
	}
	if p.resourceGraph == nil {
		t.Error("resourceGraph client is nil")
	}
	if p.subscriptions == nil {
		t.Error("subscriptions client is nil")
	}
}
```

`New()` only constructs SDK clients — `azidentity.NewDefaultAzureCredential` builds a credential chain object without making a network call, and the ARM clients likewise don't validate credentials at construction — so this test runs safely offline in CI.

- [ ] **Step 3: Run test to verify it fails**

Run: `go test ./pkg/provider/azure/... -run TestNew_ReturnsUsableProvider -v`
Expected: FAIL (build fails — `package azure` has no `New` function yet)

- [ ] **Step 4: Implement `client.go`**

```go
package azure

import (
	"context"
	"fmt"

	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/resourcegraph/armresourcegraph"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/subscription/armsubscription"
)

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

- [ ] **Step 5: Implement `provider.go`**

```go
package azure

import (
	"fmt"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/resourcegraph/armresourcegraph"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/subscription/armsubscription"

	"github.com/TrimTechBr/cyphercloud/pkg/provider"
)

type Provider struct {
	resourceGraph resourceGraphClient
	subscriptions subscriptionsClient
}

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

// TODO(Task 4): restore the compile-time interface assertions below once
// ResolveResourceType (Task 2), ListScopes (Task 3), and ListResources/NativeQuery
// (Task 4) all exist — until then, *Provider satisfies neither interface and this
// block fails to compile:
//
//	var (
//		_ provider.Provider           = (*Provider)(nil)
//		_ provider.NativeGraphQuerier = (*Provider)(nil)
//	)
```

Note: because the assertion block is deferred, this file does not import `github.com/TrimTechBr/cyphercloud/pkg/provider` in Task 1 — only `fmt`, `azidentity`, `armresourcegraph`, and `armsubscription`. Task 4 adds the `provider` import back when it restores the assertion block for real.

- [ ] **Step 6: Create the shared test fakes**

Create `pkg/provider/azure/fakes_test.go` — these fakes are consumed by Tasks 3 and 4's tests, not Task 1's:

```go
package azure

import (
	"context"

	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/resourcegraph/armresourcegraph"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/subscription/armsubscription"
)

type fakeResourceGraphClient struct {
	resp      armresourcegraph.ClientResourcesResponse
	err       error
	lastQuery armresourcegraph.QueryRequest
}

func (f *fakeResourceGraphClient) Resources(ctx context.Context, query armresourcegraph.QueryRequest, options *armresourcegraph.ClientResourcesOptions) (armresourcegraph.ClientResourcesResponse, error) {
	f.lastQuery = query
	return f.resp, f.err
}

type fakeSubscriptionsClient struct {
	subs []*armsubscription.Subscription
	err  error
}

func (f *fakeSubscriptionsClient) ListSubscriptions(ctx context.Context) ([]*armsubscription.Subscription, error) {
	return f.subs, f.err
}
```

- [ ] **Step 7: Run test to verify it passes**

Run: `go test ./pkg/provider/azure/... -v`
Expected: PASS (`TestNew_ReturnsUsableProvider` passes; the fakes compile but have no tests calling them yet, which is fine)

- [ ] **Step 8: Commit**

```bash
git add go.mod go.sum pkg/provider/azure/provider.go pkg/provider/azure/client.go pkg/provider/azure/fakes_test.go pkg/provider/azure/provider_test.go
git commit -m "feat(azure): add Provider scaffolding, client interfaces, and test fakes"
```

---

## Task 2: `ResolveResourceType` and the alias table

**Files:**
- Create: `pkg/provider/azure/resourcetypes.go`
- Test: `pkg/provider/azure/resourcetypes_test.go`

**Interfaces:**
- Consumes: `Provider` struct (Task 1) as method receiver.
- Produces: `func (p *Provider) ResolveResourceType(ctx context.Context, kind string) (string, error)`, package var `resourceTypeAliases map[string]string`.

- [ ] **Step 1: Write the failing tests**

Create `pkg/provider/azure/resourcetypes_test.go`:

```go
package azure

import (
	"context"
	"testing"
)

func TestResolveResourceType_AliasHit(t *testing.T) {
	p := &Provider{}
	got, err := p.ResolveResourceType(context.Background(), "vm")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "Microsoft.Compute/virtualMachines" {
		t.Errorf("got %q, want %q", got, "Microsoft.Compute/virtualMachines")
	}
}

func TestResolveResourceType_AliasCaseInsensitive(t *testing.T) {
	p := &Provider{}
	got, err := p.ResolveResourceType(context.Background(), "VM")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "Microsoft.Compute/virtualMachines" {
		t.Errorf("got %q, want %q", got, "Microsoft.Compute/virtualMachines")
	}
}

func TestResolveResourceType_CanonicalPassthrough(t *testing.T) {
	p := &Provider{}
	got, err := p.ResolveResourceType(context.Background(), "Microsoft.Compute/virtualMachines")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "Microsoft.Compute/virtualMachines" {
		t.Errorf("got %q, want %q", got, "Microsoft.Compute/virtualMachines")
	}
}

func TestResolveResourceType_CanonicalPassthroughCaseInsensitive(t *testing.T) {
	p := &Provider{}
	got, err := p.ResolveResourceType(context.Background(), "microsoft.compute/virtualmachines")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "Microsoft.Compute/virtualMachines" {
		t.Errorf("got %q, want %q", got, "Microsoft.Compute/virtualMachines")
	}
}

func TestResolveResourceType_UnknownTypeWithSlashAcceptedAsIs(t *testing.T) {
	p := &Provider{}
	got, err := p.ResolveResourceType(context.Background(), "Microsoft.Something/notInTable")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "Microsoft.Something/notInTable" {
		t.Errorf("got %q, want %q", got, "Microsoft.Something/notInTable")
	}
}

func TestResolveResourceType_NotFound(t *testing.T) {
	p := &Provider{}
	_, err := p.ResolveResourceType(context.Background(), "bogus")
	if err == nil {
		t.Fatal("expected error for unrecognized kind, got nil")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./pkg/provider/azure/... -run TestResolveResourceType -v`
Expected: FAIL (build fails — `ResolveResourceType` undefined)

- [ ] **Step 3: Implement `resourcetypes.go`**

```go
package azure

import (
	"context"
	"fmt"
	"strings"
)

var resourceTypeAliases = map[string]string{
	"vm":              "Microsoft.Compute/virtualMachines",
	"vms":             "Microsoft.Compute/virtualMachines",
	"disk":            "Microsoft.Compute/disks",
	"storage":         "Microsoft.Storage/storageAccounts",
	"storageaccount":  "Microsoft.Storage/storageAccounts",
	"vnet":            "Microsoft.Network/virtualNetworks",
	"subnet":          "Microsoft.Network/virtualNetworks/subnets",
	"nsg":             "Microsoft.Network/networkSecurityGroups",
	"publicip":        "Microsoft.Network/publicIPAddresses",
	"loadbalancer":    "Microsoft.Network/loadBalancers",
	"nic":             "Microsoft.Network/networkInterfaces",
	"aks":             "Microsoft.ContainerService/managedClusters",
	"sql":             "Microsoft.Sql/servers",
	"sqldb":           "Microsoft.Sql/servers/databases",
	"cosmosdb":        "Microsoft.DocumentDB/databaseAccounts",
	"keyvault":        "Microsoft.KeyVault/vaults",
	"appservice":      "Microsoft.Web/sites",
	"webapp":          "Microsoft.Web/sites",
	"functionapp":     "Microsoft.Web/sites",
	"resourcegroup":   "Microsoft.Resources/subscriptions/resourceGroups",
	"rg":              "Microsoft.Resources/subscriptions/resourceGroups",
	"acr":             "Microsoft.ContainerRegistry/registries",
	"appinsights":     "Microsoft.Insights/components",
	"logworkspace":    "Microsoft.OperationalInsights/workspaces",
	"redis":           "Microsoft.Cache/Redis",
	"servicebus":      "Microsoft.ServiceBus/namespaces",
	"eventhub":        "Microsoft.EventHub/namespaces",
	"apim":            "Microsoft.ApiManagement/service",
	"cdn":             "Microsoft.Cdn/profiles",
	"trafficmanager":  "Microsoft.Network/trafficManagerProfiles",
	"appgateway":      "Microsoft.Network/applicationGateways",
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
		return kind, nil
	}
	return "", fmt.Errorf("unrecognized resource kind %q — use a known alias or the full Azure resource type (e.g. \"Microsoft.Compute/virtualMachines\")", kind)
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./pkg/provider/azure/... -v`
Expected: PASS (all `TestResolveResourceType_*` and Task 1's test pass)

- [ ] **Step 5: Commit**

```bash
git add pkg/provider/azure/resourcetypes.go pkg/provider/azure/resourcetypes_test.go
git commit -m "feat(azure): add ResolveResourceType and the alias table"
```

---

## Task 3: `ListScopes`

**Files:**
- Create: `pkg/provider/azure/scopes.go`
- Test: `pkg/provider/azure/scopes_test.go`

**Interfaces:**
- Consumes: `Provider.subscriptions subscriptionsClient` (Task 1), `fakeSubscriptionsClient` (Task 1), `provider.ScopeInfo{ID, DisplayName string}` (already exists in `pkg/provider/interface.go`).
- Produces: `func (p *Provider) ListScopes(ctx context.Context) ([]provider.ScopeInfo, error)`.

- [ ] **Step 1: Write the failing tests**

Create `pkg/provider/azure/scopes_test.go`:

```go
package azure

import (
	"context"
	"errors"
	"testing"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/to"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/subscription/armsubscription"
)

func TestListScopes_MapsSubscriptions(t *testing.T) {
	fake := &fakeSubscriptionsClient{
		subs: []*armsubscription.Subscription{
			{
				SubscriptionID: to.Ptr("11111111-1111-1111-1111-111111111111"),
				DisplayName:    to.Ptr("Production"),
			},
			{
				SubscriptionID: to.Ptr("22222222-2222-2222-2222-222222222222"),
				DisplayName:    nil,
			},
		},
	}
	p := &Provider{subscriptions: fake}

	scopes, err := p.ListScopes(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(scopes) != 2 {
		t.Fatalf("got %d scopes, want 2", len(scopes))
	}
	if scopes[0].ID != "11111111-1111-1111-1111-111111111111" || scopes[0].DisplayName != "Production" {
		t.Errorf("scopes[0] = %+v, want ID=11111111-... DisplayName=Production", scopes[0])
	}
	if scopes[1].ID != "22222222-2222-2222-2222-222222222222" || scopes[1].DisplayName != "22222222-2222-2222-2222-222222222222" {
		t.Errorf("scopes[1] = %+v, want DisplayName to fall back to ID", scopes[1])
	}
}

func TestListScopes_SkipsSubscriptionsWithNilID(t *testing.T) {
	fake := &fakeSubscriptionsClient{
		subs: []*armsubscription.Subscription{
			{SubscriptionID: nil, DisplayName: to.Ptr("Orphan")},
		},
	}
	p := &Provider{subscriptions: fake}

	scopes, err := p.ListScopes(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(scopes) != 0 {
		t.Errorf("got %d scopes, want 0", len(scopes))
	}
}

func TestListScopes_PropagatesError(t *testing.T) {
	fake := &fakeSubscriptionsClient{err: errors.New("boom")}
	p := &Provider{subscriptions: fake}

	_, err := p.ListScopes(context.Background())
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
```

`github.com/Azure/azure-sdk-for-go/sdk/azcore/to` is already available — it's part of the `azcore` module pulled in transitively by Task 1's `go get` (it does not need its own `go get`).

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./pkg/provider/azure/... -run TestListScopes -v`
Expected: FAIL (build fails — `ListScopes` undefined)

- [ ] **Step 3: Implement `scopes.go`**

```go
package azure

import (
	"context"
	"fmt"

	"github.com/TrimTechBr/cyphercloud/pkg/provider"
)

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

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./pkg/provider/azure/... -v`
Expected: PASS (all `TestListScopes_*` and every earlier task's tests pass)

- [ ] **Step 5: Commit**

```bash
git add pkg/provider/azure/scopes.go pkg/provider/azure/scopes_test.go
git commit -m "feat(azure): add ListScopes"
```

---

## Task 4: `NativeQuery`, `ListResources`, KQL helpers, and the deferred interface assertions

**Files:**
- Create: `pkg/provider/azure/query.go`
- Test: `pkg/provider/azure/query_test.go`
- Modify: `pkg/provider/azure/provider.go` (restore the interface assertions Task 1 deferred — see Step 6 below)

**Interfaces:**
- Consumes: `Provider.resourceGraph resourceGraphClient` (Task 1), `fakeResourceGraphClient` (Task 1), `provider.CompiledQuery{Raw string, Scope Scope}`, `provider.Scope{Contexts []string}`, `provider.QueryResult{Rows []map[string]any}`, `provider.ResourceRef{Type string, Data json.RawMessage}` (all already exist in `pkg/provider/interface.go`).
- Produces: `func (p *Provider) NativeQuery(ctx context.Context, query provider.CompiledQuery) (provider.QueryResult, error)`, `func (p *Provider) ListResources(ctx context.Context, resourceType string, scope provider.Scope) ([]provider.ResourceRef, error)`, `func kqlStringLiteral(s string) string`, `func toRows(data any) ([]map[string]any, error)`.

Note: Task 1 originally shipped `provider.go`'s interface assertions (`var _ provider.Provider = (*Provider)(nil)`, `var _ provider.NativeGraphQuerier = (*Provider)(nil)`) directly, but they don't compile until `*Provider` implements every method both interfaces require. `ResolveResourceType` (Task 2) and `ListScopes` (Task 3) already landed; this task adds the last two methods (`ListResources`, `NativeQuery`), so it is the task that completes both interfaces — Step 6 below restores the assertion block Task 1 deferred behind a `TODO` comment.

- [ ] **Step 1: Write the failing tests**

Create `pkg/provider/azure/query_test.go`:

```go
package azure

import (
	"context"
	"errors"
	"testing"

	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/resourcegraph/armresourcegraph"

	"github.com/TrimTechBr/cyphercloud/pkg/provider"
)

func TestNativeQuery_Success(t *testing.T) {
	fake := &fakeResourceGraphClient{
		resp: armresourcegraph.ClientResourcesResponse{
			QueryResponse: armresourcegraph.QueryResponse{
				Data: []any{
					map[string]any{"id": "res1", "name": "vm1"},
					map[string]any{"id": "res2", "name": "vm2"},
				},
			},
		},
	}
	p := &Provider{resourceGraph: fake}

	result, err := p.NativeQuery(context.Background(), provider.CompiledQuery{
		Raw:   "Resources | limit 2",
		Scope: provider.Scope{Contexts: []string{"sub-1"}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.Rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(result.Rows))
	}
	if result.Rows[0]["id"] != "res1" {
		t.Errorf("Rows[0][\"id\"] = %v, want res1", result.Rows[0]["id"])
	}
	if fake.lastQuery.Query == nil || *fake.lastQuery.Query != "Resources | limit 2" {
		t.Errorf("query not passed through correctly: %+v", fake.lastQuery)
	}
	if len(fake.lastQuery.Subscriptions) != 1 || *fake.lastQuery.Subscriptions[0] != "sub-1" {
		t.Errorf("subscriptions not passed through correctly: %+v", fake.lastQuery.Subscriptions)
	}
}

func TestNativeQuery_EmptyScope(t *testing.T) {
	p := &Provider{resourceGraph: &fakeResourceGraphClient{}}

	_, err := p.NativeQuery(context.Background(), provider.CompiledQuery{Raw: "Resources"})
	if err == nil {
		t.Fatal("expected error for empty scope, got nil")
	}
}

func TestNativeQuery_APIError(t *testing.T) {
	fake := &fakeResourceGraphClient{err: errors.New("boom")}
	p := &Provider{resourceGraph: fake}

	_, err := p.NativeQuery(context.Background(), provider.CompiledQuery{
		Raw:   "Resources",
		Scope: provider.Scope{Contexts: []string{"sub-1"}},
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestNativeQuery_MalformedResponse(t *testing.T) {
	fake := &fakeResourceGraphClient{
		resp: armresourcegraph.ClientResourcesResponse{
			QueryResponse: armresourcegraph.QueryResponse{Data: "not a slice"},
		},
	}
	p := &Provider{resourceGraph: fake}

	_, err := p.NativeQuery(context.Background(), provider.CompiledQuery{
		Raw:   "Resources",
		Scope: provider.Scope{Contexts: []string{"sub-1"}},
	})
	if err == nil {
		t.Fatal("expected error for malformed response, got nil")
	}
}

func TestNativeQuery_MalformedRow(t *testing.T) {
	fake := &fakeResourceGraphClient{
		resp: armresourcegraph.ClientResourcesResponse{
			QueryResponse: armresourcegraph.QueryResponse{Data: []any{"not a map"}},
		},
	}
	p := &Provider{resourceGraph: fake}

	_, err := p.NativeQuery(context.Background(), provider.CompiledQuery{
		Raw:   "Resources",
		Scope: provider.Scope{Contexts: []string{"sub-1"}},
	})
	if err == nil {
		t.Fatal("expected error for malformed row, got nil")
	}
}

func TestListResources_BuildsKQLAndReencodesRows(t *testing.T) {
	fake := &fakeResourceGraphClient{
		resp: armresourcegraph.ClientResourcesResponse{
			QueryResponse: armresourcegraph.QueryResponse{
				Data: []any{
					map[string]any{"id": "res1"},
				},
			},
		},
	}
	p := &Provider{resourceGraph: fake}

	refs, err := p.ListResources(context.Background(), "Microsoft.Compute/virtualMachines", provider.Scope{Contexts: []string{"sub-1"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(refs) != 1 {
		t.Fatalf("got %d refs, want 1", len(refs))
	}
	if refs[0].Type != "Microsoft.Compute/virtualMachines" {
		t.Errorf("Type = %q, want Microsoft.Compute/virtualMachines", refs[0].Type)
	}
	wantKQL := "Resources | where type =~ 'Microsoft.Compute/virtualMachines'"
	if fake.lastQuery.Query == nil || *fake.lastQuery.Query != wantKQL {
		t.Errorf("KQL = %v, want %q", fake.lastQuery.Query, wantKQL)
	}
}

func TestKqlStringLiteral_EscapesSingleQuotes(t *testing.T) {
	got := kqlStringLiteral("O'Brien")
	want := `'O\'Brien'`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./pkg/provider/azure/... -run 'TestNativeQuery|TestListResources|TestKqlStringLiteral' -v`
Expected: FAIL (build fails — `NativeQuery`, `ListResources`, `kqlStringLiteral` undefined)

- [ ] **Step 3: Implement `query.go`**

```go
package azure

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/resourcegraph/armresourcegraph"

	"github.com/TrimTechBr/cyphercloud/pkg/provider"
)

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

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./pkg/provider/azure/... -v`
Expected: PASS (every test in the package passes)

- [ ] **Step 5: Restore the interface assertions in `provider.go`**

`*Provider` now implements every method both `provider.Provider` and `provider.NativeGraphQuerier` require (`ResolveResourceType` from Task 2, `ListScopes` from Task 3, `ListResources`/`NativeQuery` from this task). Edit `pkg/provider/azure/provider.go`: replace the `TODO(Task 4)` comment block Task 1 left at the end of the file with the real assertions, and add the `provider` import (Task 1 deliberately did not import it):

```go
import (
	"fmt"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/resourcegraph/armresourcegraph"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/subscription/armsubscription"

	"github.com/TrimTechBr/cyphercloud/pkg/provider"
)
```

```go
var (
	_ provider.Provider           = (*Provider)(nil)
	_ provider.NativeGraphQuerier = (*Provider)(nil)
)
```

Run: `go build ./pkg/provider/azure/...`
Expected: succeeds — this is the first point in the plan where these assertions can compile, confirming `*Provider` genuinely satisfies both interfaces.

- [ ] **Step 6: Commit**

```bash
git add pkg/provider/azure/query.go pkg/provider/azure/query_test.go pkg/provider/azure/provider.go
git commit -m "feat(azure): add NativeQuery, ListResources, KQL helpers, and interface assertions"
```

---

## Task 5: Final verification and manual validation against the real subscription

**Files:** none created or modified — this task is verification only.

**Interfaces:**
- Consumes: everything produced by Tasks 1-4.
- Produces: nothing new; confirms the package as a whole is correct.

- [ ] **Step 1: Full package test run**

Run:
```bash
export PATH="/c/Program Files/Go/bin:$PATH"
go test ./pkg/provider/azure/... -v
```
Expected: PASS, all tests from Tasks 1-4.

- [ ] **Step 2: Whole-repository build and test**

Run:
```bash
export PATH="/c/Program Files/Go/bin:$PATH"
go build ./...
go test ./...
```
Expected: both succeed with zero errors. `pkg/provider/azure` compiling alongside the rest of the repo confirms no accidental symbol collisions or import-cycle issues with `pkg/provider`.

- [ ] **Step 3: Vet and format check**

Run:
```bash
export PATH="/c/Program Files/Go/bin:$PATH"
go vet ./pkg/provider/azure/...
gofmt -l pkg/provider/azure
```
Expected: `go vet` prints nothing (clean). `gofmt -l` prints nothing (every file already formatted — if it lists a file, run `gofmt -w` on it and re-check).

- [ ] **Step 4: Manual validation against the real Azure subscription**

This exercises the one path Task 1-4's unit tests deliberately don't cover: the real `subscriptionsClientAdapter.ListSubscriptions` pager-draining logic and actually reaching Azure Resource Graph. It is not part of `go test` and CI does not depend on it — it depends on the ambient `az login` session already active in this environment.

Write a throwaway program (not committed) to confirm end-to-end connectivity:

```bash
export PATH="/c/Program Files/Go/bin:$PATH"
mkdir -p /tmp/azure-manual-check
cat > /tmp/azure-manual-check/main.go <<'EOF'
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/TrimTechBr/cyphercloud/pkg/provider"
	azureprovider "github.com/TrimTechBr/cyphercloud/pkg/provider/azure"
)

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
	fmt.Printf("found %d accessible subscription(s)\n", len(scopes))
	for _, s := range scopes {
		fmt.Printf("  %s (%s)\n", s.DisplayName, s.ID)
	}
	if len(scopes) == 0 {
		log.Fatal("expected at least one accessible subscription")
	}

	result, err := p.NativeQuery(ctx, provider.CompiledQuery{
		Raw:   "Resources | limit 1",
		Scope: provider.Scope{Contexts: []string{scopes[0].ID}},
	})
	if err != nil {
		log.Fatalf("NativeQuery failed: %v", err)
	}
	fmt.Printf("NativeQuery returned %d row(s)\n", len(result.Rows))
}
EOF
go run /tmp/azure-manual-check/main.go
rm -rf /tmp/azure-manual-check
```

Expected: prints at least one accessible subscription (the environment's active `az login` session — subscription `5112feb7-2329-4221-99d5-a699a4a907cb` — should appear in the list) and a `NativeQuery returned N row(s)` line with `N` being 0 or 1. If this step fails, do not treat it as a task failure to silently work around — report the exact error; it likely means either the `az login` session expired or one of the confirmed-but-unverified-at-runtime API shapes (`Subscription` fields, `ClientResourcesResponse.Data`) doesn't match what Azure actually returns.

Report the output of this step (subscription count/names, row count) in the task report — this is the evidence the design's "manual validation" requirement is satisfied, since nothing else in this plan exercises live Azure.

- [ ] **Step 5: Confirm interface assertions hold**

Task 1 could not include these assertions directly (`*Provider` didn't implement either interface yet) and deferred them behind a `TODO` comment; Task 4 restored them once `ListResources`/`NativeQuery` completed both interfaces (see Task 4 Step 5). By this point they are enforced at compile time by `provider.go`'s `var ( _ provider.Provider = (*Provider)(nil); _ provider.NativeGraphQuerier = (*Provider)(nil) )` — Step 2's `go build ./...` passing is sufficient confirmation; no separate action needed here beyond noting it in the report.

No commit for this task — nothing changed. Report PASS/FAIL for each step above.
