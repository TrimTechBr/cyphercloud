package azure

import (
	"context"
	"errors"
	"testing"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/to"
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

func TestNativeQuery_TruncatedResult(t *testing.T) {
	fake := &fakeResourceGraphClient{
		resp: armresourcegraph.ClientResourcesResponse{
			QueryResponse: armresourcegraph.QueryResponse{
				Data:            []any{map[string]any{"id": "res1"}},
				ResultTruncated: to.Ptr(armresourcegraph.ResultTruncatedTrue),
				Count:           to.Ptr(int64(1000)),
			},
		},
	}
	p := &Provider{resourceGraph: fake}

	_, err := p.NativeQuery(context.Background(), provider.CompiledQuery{
		Raw:   "Resources",
		Scope: provider.Scope{Contexts: []string{"sub-1"}},
	})
	if err == nil {
		t.Fatal("expected error for truncated result, got nil")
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

// TestListResources_RoutesContainerTypesToResourceContainers guards against a regression
// where ListResources hardcoded the Resources table -- a resource group, subscription or
// management group lives in ResourceContainers and would silently return zero rows there.
func TestListResources_RoutesContainerTypesToResourceContainers(t *testing.T) {
	fake := &fakeResourceGraphClient{
		resp: armresourcegraph.ClientResourcesResponse{
			QueryResponse: armresourcegraph.QueryResponse{Data: []any{}},
		},
	}
	p := &Provider{resourceGraph: fake}

	if _, err := p.ListResources(context.Background(), "Microsoft.Resources/subscriptions/resourceGroups", provider.Scope{Contexts: []string{"sub-1"}}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantKQL := "ResourceContainers | where type =~ 'Microsoft.Resources/subscriptions/resourceGroups'"
	if fake.lastQuery.Query == nil || *fake.lastQuery.Query != wantKQL {
		t.Errorf("KQL = %v, want %q", fake.lastQuery.Query, wantKQL)
	}
}

func TestNativeQuery_PassesSkipAndLimitToRequestOptions(t *testing.T) {
	fake := &fakeResourceGraphClient{
		resp: armresourcegraph.ClientResourcesResponse{
			QueryResponse: armresourcegraph.QueryResponse{Data: []any{}},
		},
	}
	p := &Provider{resourceGraph: fake}
	skip := 20
	limit := 10

	_, err := p.NativeQuery(context.Background(), provider.CompiledQuery{
		Raw:   "Resources",
		Scope: provider.Scope{Contexts: []string{"sub-1"}},
		Skip:  &skip,
		Limit: &limit,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fake.lastQuery.Options == nil {
		t.Fatal("expected Options to be set")
	}
	if fake.lastQuery.Options.Skip == nil || *fake.lastQuery.Options.Skip != 20 {
		t.Errorf("Options.Skip = %v, want 20", fake.lastQuery.Options.Skip)
	}
	if fake.lastQuery.Options.Top == nil || *fake.lastQuery.Options.Top != 10 {
		t.Errorf("Options.Top = %v, want 10", fake.lastQuery.Options.Top)
	}
}

func TestNativeQuery_NoOptionsWhenSkipAndLimitUnset(t *testing.T) {
	fake := &fakeResourceGraphClient{
		resp: armresourcegraph.ClientResourcesResponse{
			QueryResponse: armresourcegraph.QueryResponse{Data: []any{}},
		},
	}
	p := &Provider{resourceGraph: fake}

	_, err := p.NativeQuery(context.Background(), provider.CompiledQuery{
		Raw:   "Resources",
		Scope: provider.Scope{Contexts: []string{"sub-1"}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fake.lastQuery.Options != nil {
		t.Errorf("expected Options to be nil, got %+v", fake.lastQuery.Options)
	}
}

func TestKqlStringLiteral_EscapesSingleQuotes(t *testing.T) {
	got := kqlStringLiteral("O'Brien")
	want := `'O\'Brien'`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestKqlStringLiteral_EscapesBackslashes(t *testing.T) {
	got := kqlStringLiteral(`x/y\`)
	want := `'x/y\\'`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
