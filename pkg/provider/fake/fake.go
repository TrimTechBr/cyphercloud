// pkg/provider/fake/fake.go
package fake

import "github.com/avitaltamir/cyphernetes/pkg/provider"

// Provider is a configurable fake implementation of provider.Provider and
// provider.NativeGraphQuerier, for use in tests. Set only the func fields a given test needs;
// calling an unset func will panic with a nil-pointer error, which is a clear signal the test
// exercised a path it didn't configure.
type Provider struct {
	ResolveResourceTypeFunc func(kind string) (string, error)
	ListResourcesFunc       func(resourceType string, scope provider.Scope) ([]provider.ResourceRef, error)
	ListScopesFunc          func() ([]provider.ScopeInfo, error)
	NativeQueryFunc         func(query provider.CompiledQuery) (provider.QueryResult, error)
}

func (p *Provider) ResolveResourceType(kind string) (string, error) {
	return p.ResolveResourceTypeFunc(kind)
}

func (p *Provider) ListResources(resourceType string, scope provider.Scope) ([]provider.ResourceRef, error) {
	return p.ListResourcesFunc(resourceType, scope)
}

func (p *Provider) ListScopes() ([]provider.ScopeInfo, error) {
	return p.ListScopesFunc()
}

func (p *Provider) NativeQuery(query provider.CompiledQuery) (provider.QueryResult, error) {
	return p.NativeQueryFunc(query)
}
