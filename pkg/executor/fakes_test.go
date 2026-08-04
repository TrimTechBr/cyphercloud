package executor

import (
	"context"

	"github.com/TrimTechBr/cyphercloud/pkg/provider"
)

// fakeProvider implements both provider.Provider and provider.NativeGraphQuerier.
type fakeProvider struct {
	scopes       []provider.ScopeInfo
	scopesErr    error
	queryResult  provider.QueryResult
	queryErr     error
	lastQuery    provider.CompiledQuery
	resolveTypes map[string]string
}

func (f *fakeProvider) ResolveResourceType(ctx context.Context, kind string) (string, error) {
	if t, ok := f.resolveTypes[kind]; ok {
		return t, nil
	}
	return kind, nil
}

func (f *fakeProvider) ListResources(ctx context.Context, resourceType string, scope provider.Scope) ([]provider.ResourceRef, error) {
	return nil, nil
}

func (f *fakeProvider) ListScopes(ctx context.Context) ([]provider.ScopeInfo, error) {
	return f.scopes, f.scopesErr
}

func (f *fakeProvider) NativeQuery(ctx context.Context, query provider.CompiledQuery) (provider.QueryResult, error) {
	f.lastQuery = query
	return f.queryResult, f.queryErr
}

// nonQuerierProvider implements provider.Provider but not provider.NativeGraphQuerier.
type nonQuerierProvider struct{}

func (nonQuerierProvider) ResolveResourceType(ctx context.Context, kind string) (string, error) {
	return kind, nil
}
func (nonQuerierProvider) ListResources(ctx context.Context, resourceType string, scope provider.Scope) ([]provider.ResourceRef, error) {
	return nil, nil
}
func (nonQuerierProvider) ListScopes(ctx context.Context) ([]provider.ScopeInfo, error) {
	return nil, nil
}
