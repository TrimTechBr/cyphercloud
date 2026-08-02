package provider

import "encoding/json"

// ResourceRef is a single resource as returned by a cloud, in its native JSON shape.
type ResourceRef struct {
	Type string // canonical resource type, e.g. "Microsoft.Compute/virtualMachines"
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
	Contexts []string
}

// Provider is the Tier 1 contract. Every cloud implementation must satisfy this, whether or
// not it also has a native query engine.
type Provider interface {
	// ResolveResourceType maps a user-typed kind (e.g. "vm") to the cloud's canonical
	// resource type string.
	ResolveResourceType(kind string) (string, error)

	// ListResources is the generic fallback path: fetch resources of a type within a scope.
	ListResources(resourceType string, scope Scope) ([]ResourceRef, error)

	// ListScopes discovers the scopes (subscriptions/accounts/projects) the active
	// credential can access.
	ListScopes() ([]ScopeInfo, error)
}

// NativeGraphQuerier is the Tier 2, optional capability. A provider implements this only if
// the cloud has a query engine capable of joining across resource types and across scopes
// in a single call.
type NativeGraphQuerier interface {
	NativeQuery(query CompiledQuery) (QueryResult, error)
}

// CompiledQuery is a query compiled from the AST into a cloud-native query language, along
// with the scope it should run against.
type CompiledQuery struct {
	Raw   string
	Scope Scope
}

// QueryResult is the generic tabular result of a NativeQuery call.
type QueryResult struct {
	Rows []map[string]any
}
