package azure

import (
	"context"
	"testing"
)

func TestResolveResourceType_AliasHit(t *testing.T) {
	p := &Provider{}
	got, err := p.ResolveResourceType(context.Background(), "vm")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "Microsoft.Compute/virtualMachines" {
		t.Errorf("got %q, want %q", got, "Microsoft.Compute/virtualMachines")
	}
}

func TestResolveResourceType_AliasCaseInsensitive(t *testing.T) {
	p := &Provider{}
	got, err := p.ResolveResourceType(context.Background(), "VM")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "Microsoft.Compute/virtualMachines" {
		t.Errorf("got %q, want %q", got, "Microsoft.Compute/virtualMachines")
	}
}

func TestResolveResourceType_CanonicalPassthrough(t *testing.T) {
	p := &Provider{}
	got, err := p.ResolveResourceType(context.Background(), "Microsoft.Compute/virtualMachines")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "Microsoft.Compute/virtualMachines" {
		t.Errorf("got %q, want %q", got, "Microsoft.Compute/virtualMachines")
	}
}

func TestResolveResourceType_CanonicalPassthroughCaseInsensitive(t *testing.T) {
	p := &Provider{}
	got, err := p.ResolveResourceType(context.Background(), "microsoft.compute/virtualmachines")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "Microsoft.Compute/virtualMachines" {
		t.Errorf("got %q, want %q", got, "Microsoft.Compute/virtualMachines")
	}
}

func TestResolveResourceType_UnknownTypeWithSlashAcceptedAsIs(t *testing.T) {
	p := &Provider{}
	got, err := p.ResolveResourceType(context.Background(), "Microsoft.Something/notInTable")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "Microsoft.Something/notInTable" {
		t.Errorf("got %q, want %q", got, "Microsoft.Something/notInTable")
	}
}

func TestResolveResourceType_NotFound(t *testing.T) {
	p := &Provider{}
	_, err := p.ResolveResourceType(context.Background(), "bogus")
	if err == nil {
		t.Fatal("expected error for unrecognized kind, got nil")
	}
}
