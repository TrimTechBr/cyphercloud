// pkg/provider/fake/fake_test.go
package fake_test

import (
	"testing"

	"github.com/avitaltamir/cyphernetes/pkg/provider"
	"github.com/avitaltamir/cyphernetes/pkg/provider/fake"
)

var (
	_ provider.Provider           = (*fake.Provider)(nil)
	_ provider.NativeGraphQuerier = (*fake.Provider)(nil)
)

func TestFakeProvider_ListScopes(t *testing.T) {
	p := &fake.Provider{
		ListScopesFunc: func() ([]provider.ScopeInfo, error) {
			return []provider.ScopeInfo{{ID: "sub-1", DisplayName: "prod-sub"}}, nil
		},
	}

	scopes, err := p.ListScopes()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(scopes) != 1 || scopes[0].DisplayName != "prod-sub" {
		t.Fatalf("got %+v, want one scope with DisplayName prod-sub", scopes)
	}
}

func TestFakeProvider_AsNativeGraphQuerier(t *testing.T) {
	p := &fake.Provider{
		NativeQueryFunc: func(query provider.CompiledQuery) (provider.QueryResult, error) {
			return provider.QueryResult{Rows: []map[string]any{{"name": "vm1"}}}, nil
		},
	}

	var pr provider.Provider = p
	nq, ok := pr.(provider.NativeGraphQuerier)
	if !ok {
		t.Fatal("expected fake.Provider to implement NativeGraphQuerier")
	}

	result, err := nq.NativeQuery(provider.CompiledQuery{Raw: "Resources | limit 1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.Rows) != 1 || result.Rows[0]["name"] != "vm1" {
		t.Fatalf("got %+v, want one row with name vm1", result.Rows)
	}
}
