package kql

import "testing"

func TestTableFor_ResourceGroup(t *testing.T) {
	got := TableFor(ResourceGroupType)
	if got != "ResourceContainers" {
		t.Errorf("TableFor(%q) = %q, want %q", ResourceGroupType, got, "ResourceContainers")
	}
}

func TestTableFor_ResourceGroupCaseInsensitive(t *testing.T) {
	got := TableFor("microsoft.resources/subscriptions/resourcegroups")
	if got != "ResourceContainers" {
		t.Errorf("TableFor (case-insensitive) = %q, want %q", got, "ResourceContainers")
	}
}

func TestTableFor_EverythingElseIsResources(t *testing.T) {
	cases := []string{
		"Microsoft.Compute/virtualMachines",
		"Microsoft.Network/networkInterfaces",
		"",
	}
	for _, c := range cases {
		if got := TableFor(c); got != "Resources" {
			t.Errorf("TableFor(%q) = %q, want %q", c, got, "Resources")
		}
	}
}

func TestStringLiteral_MatchesInternalEscaping(t *testing.T) {
	// StringLiteral is an exported wrapper around the package's own escaping --
	// this just confirms the wrapper actually delegates, not a re-test of escaping rules
	// (kqlstring_test.go already covers those exhaustively).
	if got, want := StringLiteral("it's a test"), kqlStringLiteral("it's a test"); got != want {
		t.Errorf("StringLiteral(...) = %q, want %q (kqlStringLiteral's own output)", got, want)
	}
}
