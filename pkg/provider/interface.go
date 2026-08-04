package provider

import (
	"context"
	"encoding/json"
)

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
	ResolveResourceType(ctx context.Context, kind string) (string, error)

	// ListResources is the generic fallback path: fetch resources of a type within a scope.
	ListResources(ctx context.Context, resourceType string, scope Scope) ([]ResourceRef, error)

	// ListScopes discovers the scopes (subscriptions/accounts/projects) the active
	// credential can access.
	ListScopes(ctx context.Context) ([]ScopeInfo, error)
}

// NativeGraphQuerier is the Tier 2, optional capability. A provider implements this only if
// the cloud has a query engine capable of joining across resource types and across scopes
// in a single call.
type NativeGraphQuerier interface {
	NativeQuery(ctx context.Context, query CompiledQuery) (QueryResult, error)
}

// CompiledQuery is a query compiled from the AST into a cloud-native query language, along
// with the scope it should run against. Skip and Limit carry pagination controls that some
// cloud query languages cannot express in the query text itself (e.g. Azure Resource Graph's
// KQL dialect has no in-query SKIP at all — it's an API-level control, and gets silently
// ignored whenever the query text itself contains a take/limit operator) — they must be
// passed through the provider's own API-level paging options instead.
type CompiledQuery struct {
	Raw   string
	Scope Scope
	Skip  *int
	Limit *int
}

// QueryResult is the generic tabular result of a NativeQuery call.
type QueryResult struct {
	Rows []map[string]any
}
