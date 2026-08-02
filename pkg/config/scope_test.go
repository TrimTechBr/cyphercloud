// pkg/config/scope_test.go
package config_test

import (
	"slices"
	"testing"

	"github.com/avitaltamir/cyphernetes/pkg/config"
	"github.com/avitaltamir/cyphernetes/pkg/provider"
)

func discoveredFixture() []provider.ScopeInfo {
	return []provider.ScopeInfo{
		{ID: "id-1", DisplayName: "prod-sub"},
		{ID: "id-2", DisplayName: "shared-sub"},
		{ID: "id-3", DisplayName: "sandbox-sub"},
	}
}

func TestResolveScope_NoRequested_ReturnsAllDiscovered(t *testing.T) {
	scope, err := config.ResolveScope(discoveredFixture(), config.ProfileConfig{}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"id-1", "id-2", "id-3"}
	if !slices.Equal(scope.Contexts, want) {
		t.Fatalf("Contexts = %v, want %v", scope.Contexts, want)
	}
}

func TestResolveScope_NoRequested_RespectsFilter(t *testing.T) {
	profile := config.ProfileConfig{SubscriptionFilter: []string{"id-1", "id-3"}}
	scope, err := config.ResolveScope(discoveredFixture(), profile, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"id-1", "id-3"}
	if !slices.Equal(scope.Contexts, want) {
		t.Fatalf("Contexts = %v, want %v", scope.Contexts, want)
	}
}

func TestResolveScope_RequestedByDisplayName(t *testing.T) {
	scope, err := config.ResolveScope(discoveredFixture(), config.ProfileConfig{}, []string{"prod-sub", "shared-sub"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"id-1", "id-2"}
	if !slices.Equal(scope.Contexts, want) {
		t.Fatalf("Contexts = %v, want %v", scope.Contexts, want)
	}
}

func TestResolveScope_RequestedByRawID(t *testing.T) {
	scope, err := config.ResolveScope(discoveredFixture(), config.ProfileConfig{}, []string{"id-2"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(scope.Contexts) != 1 || scope.Contexts[0] != "id-2" {
		t.Fatalf("Contexts = %v, want [id-2]", scope.Contexts)
	}
}

func TestResolveScope_UnknownName_ReturnsError(t *testing.T) {
	_, err := config.ResolveScope(discoveredFixture(), config.ProfileConfig{}, []string{"does-not-exist"})
	if err == nil {
		t.Fatal("expected an error for an unknown scope name, got nil")
	}
}

func TestResolveScope_RequestedNameExcludedByFilter_ReturnsError(t *testing.T) {
	profile := config.ProfileConfig{SubscriptionFilter: []string{"id-1"}}
	_, err := config.ResolveScope(discoveredFixture(), profile, []string{"shared-sub"})
	if err == nil {
		t.Fatal("expected an error when the requested scope is excluded by the filter, got nil")
	}
}

func TestResolveScope_NothingDiscovered_ReturnsError(t *testing.T) {
	_, err := config.ResolveScope(nil, config.ProfileConfig{}, nil)
	if err == nil {
		t.Fatal("expected an error when nothing was discovered, got nil")
	}
}

func TestResolveScope_FilterExcludesEverything_ReturnsError(t *testing.T) {
	profile := config.ProfileConfig{SubscriptionFilter: []string{"id-does-not-exist"}}
	discoveredErr, err := config.ResolveScope(discoveredFixture(), profile, nil)
	if err == nil {
		t.Fatalf("expected an error when the filter excludes every discovered scope, got scope %+v", discoveredErr)
	}
}

func TestResolveScope_NothingDiscoveredVsFilterExcludesEverything_DistinctErrors(t *testing.T) {
	_, noneDiscoveredErr := config.ResolveScope(nil, config.ProfileConfig{}, nil)
	profile := config.ProfileConfig{SubscriptionFilter: []string{"id-does-not-exist"}}
	_, filteredOutErr := config.ResolveScope(discoveredFixture(), profile, nil)

	if noneDiscoveredErr == nil || filteredOutErr == nil {
		t.Fatalf("expected both cases to error, got %v and %v", noneDiscoveredErr, filteredOutErr)
	}
	if noneDiscoveredErr.Error() == filteredOutErr.Error() {
		t.Fatalf("expected distinct error text for the two empty-scope cases, both were %q", noneDiscoveredErr.Error())
	}
}

func TestResolveScope_DuplicateRequested_DeduplicatesContexts(t *testing.T) {
	// "prod-sub" (by name) and "id-1" (by ID) refer to the same scope.
	scope, err := config.ResolveScope(discoveredFixture(), config.ProfileConfig{}, []string{"prod-sub", "prod-sub", "id-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"id-1"}
	if !slices.Equal(scope.Contexts, want) {
		t.Fatalf("Contexts = %v, want %v", scope.Contexts, want)
	}
}
