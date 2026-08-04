package kql

import "strings"

// ResourceGroupType, SubscriptionType and ManagementGroupType are the canonical Azure Resource
// Graph types for the three container kinds the ResourceContainers table holds -- everything
// else (individual resources) lives in Resources.
const (
	ResourceGroupType   = "Microsoft.Resources/subscriptions/resourceGroups"
	SubscriptionType    = "Microsoft.Resources/subscriptions"
	ManagementGroupType = "Microsoft.Management/managementGroups"
)

// TableFor returns the Azure Resource Graph table a canonical resource type is queried from.
func TableFor(canonicalType string) string {
	switch {
	case strings.EqualFold(canonicalType, ResourceGroupType),
		strings.EqualFold(canonicalType, SubscriptionType),
		strings.EqualFold(canonicalType, ManagementGroupType):
		return "ResourceContainers"
	default:
		return "Resources"
	}
}

// StringLiteral exports kqlStringLiteral for pkg/executor's GetResourceProperties, which
// builds a raw KQL query outside the normal AST-compilation path and has no other way to
// safely embed a value in KQL.
func StringLiteral(s string) string {
	return kqlStringLiteral(s)
}
