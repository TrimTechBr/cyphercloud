// pkg/provider/fake/fake_test.go
package fake_test

import (
	"context"
	"testing"

	"github.com/avitaltamir/cyphernetes/pkg/provider"
	"github.com/avitaltamir/cyphernetes/pkg/provider/fake"
)

var (
	_ provider.Provider           = (*fake.Provider)(nil)
	_ provider.NativeGraphQuerier = (*fake.Provider)(nil)
)

func TestFakeProvider_ResolveResourceType(t *testing.T) {
	p := &fake.Provider{
		ResolveResourceTypeFunc: func(ctx context.Context, kind string) (string, error) {
			if kind != "vm" {
				t.Fatalf("kind = %q, want %q", kind, "vm")
			}
			return "Microsoft.Compute/virtualMachines", nil
		},
	}

	got, err := p.ResolveResourceType(context.Background(), "vm")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "Microsoft.Compute/virtualMachines" {
		t.Fatalf("got %q, want %q", got, "Microsoft.Compute/virtualMachines")
	}
}

func TestFakeProvider_ListResources(t *testing.T) {
	p := &fake.Provider{
		ListResourcesFunc: func(ctx context.Context, resourceType string, scope provider.Scope) ([]provider.ResourceRef, error) {
			if resourceType != "Microsoft.Compute/virtualMachines" {
				t.Fatalf("resourceType = %q, want %q", resourceType, "Microsoft.Compute/virtualMachines")
			}
			return []provider.ResourceRef{{Type: resourceType}}, nil
		},
	}

	refs, err := p.ListResources(context.Background(), "Microsoft.Compute/virtualMachines", provider.Scope{Contexts: []string{"sub-1"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(refs) != 1 || refs[0].Type != "Microsoft.Compute/virtualMachines" {
		t.Fatalf("got %+v, want one ref of type Microsoft.Compute/virtualMachines", refs)
	}
}

func TestFakeProvider_ListScopes(t *testing.T) {
	p := &fake.Provider{
		ListScopesFunc: func(ctx context.Context) ([]provider.ScopeInfo, error) {
			return []provider.ScopeInfo{{ID: "sub-1", DisplayName: "prod-sub"}}, nil
		},
	}

	scopes, err := p.ListScopes(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(scopes) != 1 || scopes[0].DisplayName != "prod-sub" {
		t.Fatalf("got %+v, want one scope with DisplayName prod-sub", scopes)
	}
}

func TestFakeProvider_AsNativeGraphQuerier(t *testing.T) {
	p := &fake.Provider{
		NativeQueryFunc: func(ctx context.Context, query provider.CompiledQuery) (provider.QueryResult, error) {
			return provider.QueryResult{Rows: []map[string]any{{"name": "vm1"}}}, nil
		},
	}

	var pr provider.Provider = p
	nq, ok := pr.(provider.NativeGraphQuerier)
	if !ok {
		t.Fatal("expected fake.Provider to implement NativeGraphQuerier")
	}

	result, err := nq.NativeQuery(context.Background(), provider.CompiledQuery{Raw: "Resources | limit 1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.Rows) != 1 || result.Rows[0]["name"] != "vm1" {
		t.Fatalf("got %+v, want one row with name vm1", result.Rows)
	}
}
