package kql

import "strings"

// ResourceGroupType is the canonical Azure Resource Graph type for a resource group.
// Resource groups (and subscriptions, not modeled yet) live in the ResourceContainers table,
// never in Resources, which holds only individual resources.
const ResourceGroupType = "Microsoft.Resources/subscriptions/resourceGroups"

// TableFor returns the Azure Resource Graph table a canonical resource type is queried from.
func TableFor(canonicalType string) string {
	if strings.EqualFold(canonicalType, ResourceGroupType) {
		return "ResourceContainers"
	}
	return "Resources"
}

// StringLiteral exports kqlStringLiteral for pkg/executor's GetResourceProperties, which
// builds a raw KQL query outside the normal AST-compilation path and has no other way to
// safely embed a value in KQL.
func StringLiteral(s string) string {
	return kqlStringLiteral(s)
}
