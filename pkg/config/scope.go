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
// If requested is non-empty, each name is matched against the filtered scopes by DisplayName
// first, then by ID — this lets a query use either a human-friendly name or a raw ID to refer
// to any scope that survived the filter (matching happens against the already-filtered list, so
// this is not a way to reach a scope the filter excluded).
func ResolveScope(discovered []provider.ScopeInfo, profile ProfileConfig, requested []string) (provider.Scope, error) {
	available := applyFilter(discovered, profile.SubscriptionFilter)

	if len(available) == 0 {
		if len(discovered) == 0 {
			return provider.Scope{}, fmt.Errorf("no scopes discovered — check credentials and cloud access")
		}
		return provider.Scope{}, fmt.Errorf("subscription filter excluded all %d discovered scope(s)", len(discovered))
	}

	if len(requested) == 0 {
		scope := provider.Scope{}
		for _, s := range available {
			scope.Contexts = append(scope.Contexts, s.ID)
		}
		return scope, nil
	}

	scope := provider.Scope{}
	seen := make(map[string]bool, len(requested))
	for _, name := range requested {
		id, ok := findByNameOrID(available, name)
		if !ok {
			return provider.Scope{}, fmt.Errorf("scope %q not found — available: %s", name, availableNames(available))
		}
		if seen[id] {
			continue
		}
		seen[id] = true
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

const maxAvailableNamesShown = 10

// availableNames renders a scope list for an error message. Each entry shows both DisplayName
// and ID, since a user might have typed either. The list is capped at maxAvailableNamesShown
// entries, with a trailing note of how many more there are, so a large discovered set doesn't
// blow up the error text.
func availableNames(scopes []provider.ScopeInfo) string {
	shown := scopes
	truncated := 0
	if len(scopes) > maxAvailableNamesShown {
		shown = scopes[:maxAvailableNamesShown]
		truncated = len(scopes) - maxAvailableNamesShown
	}

	names := make([]string, len(shown))
	for i, s := range shown {
		names[i] = fmt.Sprintf("%s (%s)", s.DisplayName, s.ID)
	}

	list := strings.Join(names, ", ")
	if truncated > 0 {
		list = fmt.Sprintf("%s, and %d more", list, truncated)
	}
	return list
}
