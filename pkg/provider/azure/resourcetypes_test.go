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

// TestResolveResourceType_CAFAliases spot-checks the Cloud Adoption Framework
// abbreviation aliases: a few ordinary ones, plus the two cases where a CAF
// abbreviation collided across resource types and had to be split (proj,
// afd), plus that "rg" still resolves to the ResourceGroupType sentinel
// rather than the CAF page's literal (and structurally different) type.
func TestResolveResourceType_CAFAliases(t *testing.T) {
	p := &Provider{}
	cases := map[string]string{
		"kv":         "Microsoft.KeyVault/vaults",
		"st":         "Microsoft.Storage/storageAccounts",
		"vmss":       "Microsoft.Compute/virtualMachineScaleSets",
		"aiproj":     "Microsoft.CognitiveServices/accounts/projects",
		"mlproj":     "Microsoft.MachineLearningServices/workspaces",
		"afd":        "Microsoft.Cdn/profiles",
		"afdclassic": "Microsoft.Network/frontDoors",
		"rg":         "Microsoft.Resources/subscriptions/resourceGroups",
	}
	for alias, want := range cases {
		got, err := p.ResolveResourceType(context.Background(), alias)
		if err != nil {
			t.Errorf("alias %q: unexpected error: %v", alias, err)
			continue
		}
		if got != want {
			t.Errorf("alias %q: got %q, want %q", alias, got, want)
		}
	}
}
