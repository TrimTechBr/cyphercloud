package kql

import (
	"context"
	"fmt"
)

// ResourceTypeResolver maps a user-typed kind (e.g. "vm") to a cloud's canonical
// resource type string. provider.Provider already satisfies this interface.
type ResourceTypeResolver interface {
	ResolveResourceType(ctx context.Context, kind string) (string, error)
}

// compileNodeStage returns the KQL pipeline stage(s) that bind varName to a
// pack_all()'d resource object, filtered by kind if kind is non-empty (a
// kindless node still gets bound, just without a type filter).
func compileNodeStage(ctx context.Context, varName, kind string, resolver ResourceTypeResolver) (string, error) {
	if kind == "" {
		return fmt.Sprintf("Resources | project %s = pack_all()", varName), nil
	}
	canonicalType, err := resolver.ResolveResourceType(ctx, kind)
	if err != nil {
		return "", fmt.Errorf("resolving resource kind %q: %w", kind, err)
	}
	return fmt.Sprintf("%s | where type =~ %s | project %s = pack_all()",
		TableFor(canonicalType), kqlStringLiteral(canonicalType), varName), nil
}
