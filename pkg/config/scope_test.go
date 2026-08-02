// pkg/config/scope_test.go
package config_test

import (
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
	if len(scope.Contexts) != len(want) {
		t.Fatalf("Contexts = %v, want %v", scope.Contexts, want)
	}
	for i, v := range want {
		if scope.Contexts[i] != v {
			t.Fatalf("Contexts = %v, want %v", scope.Contexts, want)
		}
	}
}

func TestResolveScope_NoRequested_RespectsFilter(t *testing.T) {
	profile := config.ProfileConfig{SubscriptionFilter: []string{"id-1", "id-3"}}
	scope, err := config.ResolveScope(discoveredFixture(), profile, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"id-1", "id-3"}
	if len(scope.Contexts) != len(want) {
		t.Fatalf("Contexts = %v, want %v", scope.Contexts, want)
	}
	for i, v := range want {
		if scope.Contexts[i] != v {
			t.Fatalf("Contexts = %v, want %v", scope.Contexts, want)
		}
	}
}

func TestResolveScope_RequestedByDisplayName(t *testing.T) {
	scope, err := config.ResolveScope(discoveredFixture(), config.ProfileConfig{}, []string{"prod-sub", "shared-sub"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"id-1", "id-2"}
	if len(scope.Contexts) != len(want) {
		t.Fatalf("Contexts = %v, want %v", scope.Contexts, want)
	}
	for i, v := range want {
		if scope.Contexts[i] != v {
			t.Fatalf("Contexts = %v, want %v", scope.Contexts, want)
		}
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
