// pkg/config/scope.go
package config

import (
	"fmt"
	"strings"

	"github.com/avitaltamir/cyphernetes/pkg/provider"
)

// ResolveScope determines which scopes a query should run against, given the scopes
// discovered from the cloud, the active profile's optional filter, and any scope names
// requested by the query's `IN` clause.
//
// If requested is empty, the result is every discovered scope that survives the filter.
// If requested is non-empty, each name is matched against the filtered scopes by
// DisplayName first, then by ID — this lets a query use either a human-friendly name or a
// raw ID for a scope that isn't in the filter's alias set.
func ResolveScope(discovered []provider.ScopeInfo, profile ProfileConfig, requested []string) (provider.Scope, error) {
	available := applyFilter(discovered, profile.SubscriptionFilter)

	if len(requested) == 0 {
		scope := provider.Scope{}
		for _, s := range available {
			scope.Contexts = append(scope.Contexts, s.ID)
		}
		return scope, nil
	}

	scope := provider.Scope{}
	for _, name := range requested {
		id, ok := findByNameOrID(available, name)
		if !ok {
			return provider.Scope{}, fmt.Errorf("scope %q not found — available: %s", name, availableNames(available))
		}
		scope.Contexts = append(scope.Contexts, id)
	}
	return scope, nil
}

func applyFilter(discovered []provider.ScopeInfo, filter []string) []provider.ScopeInfo {
	if len(filter) == 0 {
		return discovered
	}

	allowed := make(map[string]bool, len(filter))
	for _, id := range filter {
		allowed[id] = true
	}

	var filtered []provider.ScopeInfo
	for _, s := range discovered {
		if allowed[s.ID] {
			filtered = append(filtered, s)
		}
	}
	return filtered
}

func findByNameOrID(scopes []provider.ScopeInfo, name string) (id string, found bool) {
	for _, s := range scopes {
		if s.DisplayName == name {
			return s.ID, true
		}
	}
	for _, s := range scopes {
		if s.ID == name {
			return s.ID, true
		}
	}
	return "", false
}

func availableNames(scopes []provider.ScopeInfo) string {
	names := make([]string, len(scopes))
	for i, s := range scopes {
		names[i] = s.DisplayName
	}
	return strings.Join(names, ", ")
}
