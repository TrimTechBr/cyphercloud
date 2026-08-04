package kql

import (
	"context"
	"errors"
	"testing"
)

func TestCompileNodeStage_WithKind(t *testing.T) {
	resolver := &fakeResolver{types: map[string]string{"vm": "Microsoft.Compute/virtualMachines"}}
	got, err := compileNodeStage(context.Background(), "v", "vm", resolver)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Resources | where type =~ 'Microsoft.Compute/virtualMachines' | project v = pack_all()"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileNodeStage_Kindless(t *testing.T) {
	resolver := &fakeResolver{}
	got, err := compileNodeStage(context.Background(), "x", "", resolver)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Resources | project x = pack_all()"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileNodeStage_ResolveError(t *testing.T) {
	resolver := &fakeResolver{err: errors.New("boom")}
	_, err := compileNodeStage(context.Background(), "v", "vm", resolver)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestCompileNodeStage_ResourceGroupUsesResourceContainers(t *testing.T) {
	stage, err := compileNodeStage(context.Background(), "rg", "resourcegroup", &fakeResolver{types: map[string]string{"resourcegroup": ResourceGroupType}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := `ResourceContainers | where type =~ 'Microsoft.Resources/subscriptions/resourceGroups' | project rg = pack_all()`
	if stage != want {
		t.Errorf("got:\n%s\nwant:\n%s", stage, want)
	}
}
