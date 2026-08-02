package fake

import (
	"context"

	"github.com/avitaltamir/cyphernetes/pkg/provider"
)

// Provider is a configurable fake implementation of provider.Provider and
// provider.NativeGraphQuerier, for use in tests. Set only the func fields a given test needs;
// calling an unset func will panic with a nil-pointer error, which is a clear signal the test
// exercised a path it didn't configure.
type Provider struct {
	ResolveResourceTypeFunc func(ctx context.Context, kind string) (string, error)
	ListResourcesFunc       func(ctx context.Context, resourceType string, scope provider.Scope) ([]provider.ResourceRef, error)
	ListScopesFunc          func(ctx context.Context) ([]provider.ScopeInfo, error)
	NativeQueryFunc         func(ctx context.Context, query provider.CompiledQuery) (provider.QueryResult, error)
}

func (p *Provider) ResolveResourceType(ctx context.Context, kind string) (string, error) {
	return p.ResolveResourceTypeFunc(ctx, kind)
}

func (p *Provider) ListResources(ctx context.Context, resourceType string, scope provider.Scope) ([]provider.ResourceRef, error) {
	return p.ListResourcesFunc(ctx, resourceType, scope)
}

func (p *Provider) ListScopes(ctx context.Context) ([]provider.ScopeInfo, error) {
	return p.ListScopesFunc(ctx)
}

func (p *Provider) NativeQuery(ctx context.Context, query provider.CompiledQuery) (provider.QueryResult, error) {
	return p.NativeQueryFunc(ctx, query)
}
