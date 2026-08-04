package kql

import (
	"context"
	"fmt"
	"strings"
)

// relationshipRule compiles the join for one canonical-type pair. Compile takes
// the actual Cypher variable names from the query being compiled (the table
// itself only ever deals in canonical types, never variable names) and returns
// the full join pipeline, with fromVar as the side the rule's own FromType
// filters and toVar as the ToType side.
type relationshipRule struct {
	FromType string
	ToType   string
	Compile  func(fromVar, toVar string) string
}

// joinRule builds a rule for the common shape: filter FromType, derive a join
// key from refPath (mv-expanding first if it's an array of {id: ...} objects),
// join against a filtered ToType.
func joinRule(fromType, toType, refPath string, isArray bool) relationshipRule {
	return relationshipRule{
		FromType: fromType,
		ToType:   toType,
		Compile: func(fromVar, toVar string) string {
			var fromStage string
			if isArray {
				fromStage = fmt.Sprintf(
					"Resources | where type =~ %s | project %s = pack_all() | mv-expand ref = %s.%s | extend __fromKey = tostring(ref.id)",
					kqlStringLiteral(fromType), fromVar, fromVar, refPath,
				)
			} else {
				fromStage = fmt.Sprintf(
					"Resources | where type =~ %s | project %s = pack_all() | extend __fromKey = tostring(%s.%s.id)",
					kqlStringLiteral(fromType), fromVar, fromVar, refPath,
				)
			}
			toStage := fmt.Sprintf(
				"Resources | where type =~ %s | project %s = pack_all() | extend __toKey = tostring(%s.id)",
				kqlStringLiteral(toType), toVar, toVar,
			)
			cleanup := "__fromKey, __toKey"
			if isArray {
				cleanup += ", ref"
			}
			return fmt.Sprintf("%s | join kind=inner (%s) on $left.__fromKey == $right.__toKey | project-away %s",
				fromStage, toStage, cleanup)
		},
	}
}

// joinRuleNested builds a rule where the array element's id is nested one
// level deeper than the element itself (e.g. ipConfig.properties.subnet.id,
// not ipConfig.id) — arrayPath is the array field, nestedIdPath is the path
// from each array element to the id.
func joinRuleNested(fromType, toType, arrayPath, nestedIdPath string) relationshipRule {
	return relationshipRule{
		FromType: fromType,
		ToType:   toType,
		Compile: func(fromVar, toVar string) string {
			fromStage := fmt.Sprintf(
				"Resources | where type =~ %s | project %s = pack_all() | mv-expand item = %s.%s | extend __fromKey = tostring(item.%s) | where isnotempty(__fromKey)",
				kqlStringLiteral(fromType), fromVar, fromVar, arrayPath, nestedIdPath,
			)
			toStage := fmt.Sprintf(
				"Resources | where type =~ %s | project %s = pack_all() | extend __toKey = tostring(%s.id)",
				kqlStringLiteral(toType), toVar, toVar,
			)
			return fmt.Sprintf("%s | join kind=inner (%s) on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey, item",
				fromStage, toStage)
		},
	}
}

// resourceGroupContainsRule compiles the generic "resource group contains X" join. Unlike the
// pair-specific rules in relationshipTable, this works for any kind on the non-resource-group
// side, using the resourceGroup column every Resources row already carries natively --
// matched against the resource group's own name. No reference-ID lookup or mv-expand needed.
func resourceGroupContainsRule(otherType string) relationshipRule {
	return relationshipRule{
		FromType: ResourceGroupType,
		ToType:   otherType,
		Compile: func(fromVar, toVar string) string {
			fromStage := fmt.Sprintf(
				"%s | where type =~ %s | project %s = pack_all() | extend __fromKey = tolower(tostring(%s.name))",
				TableFor(ResourceGroupType), kqlStringLiteral(ResourceGroupType), fromVar, fromVar,
			)
			toStage := fmt.Sprintf(
				"%s | where type =~ %s | project %s = pack_all() | extend __toKey = tolower(tostring(%s.resourceGroup))",
				TableFor(otherType), kqlStringLiteral(otherType), toVar, toVar,
			)
			return fmt.Sprintf("%s | join kind=inner (%s) on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey",
				fromStage, toStage)
		},
	}
}

// subscriptionContainsRule compiles the generic "subscription contains X" join, mirroring
// resourceGroupContainsRule but keyed on the subscriptionId column that both ResourceContainers
// and Resources rows carry -- this one rule covers "subscription contains resourceGroup" and
// "subscription contains <any other resource>" alike.
func subscriptionContainsRule(otherType string) relationshipRule {
	return relationshipRule{
		FromType: SubscriptionType,
		ToType:   otherType,
		Compile: func(fromVar, toVar string) string {
			fromStage := fmt.Sprintf(
				"%s | where type =~ %s | project %s = pack_all() | extend __fromKey = tolower(tostring(%s.subscriptionId))",
				TableFor(SubscriptionType), kqlStringLiteral(SubscriptionType), fromVar, fromVar,
			)
			toStage := fmt.Sprintf(
				"%s | where type =~ %s | project %s = pack_all() | extend __toKey = tolower(tostring(%s.subscriptionId))",
				TableFor(otherType), kqlStringLiteral(otherType), toVar, toVar,
			)
			return fmt.Sprintf("%s | join kind=inner (%s) on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey",
				fromStage, toStage)
		},
	}
}

// managementGroupContainsSubscriptionRule compiles "management group contains subscription" by
// matching every entry in the subscription's properties.managementGroupAncestorsChain (the
// subscription's full ancestor chain, immediate parent through the tenant root) against the
// management group's own name. Unlike resourceGroupContainsRule/subscriptionContainsRule this
// needs an mv-expand since a subscription can sit under several ancestor management groups at
// once -- a subscription this deep in the hierarchy gets one CONTAINS edge per ancestor, not
// just its immediate parent.
func managementGroupContainsSubscriptionRule() relationshipRule {
	return relationshipRule{
		FromType: ManagementGroupType,
		ToType:   SubscriptionType,
		Compile: func(fromVar, toVar string) string {
			fromStage := fmt.Sprintf(
				"%s | where type =~ %s | project %s = pack_all() | extend __fromKey = tolower(tostring(%s.name))",
				TableFor(ManagementGroupType), kqlStringLiteral(ManagementGroupType), fromVar, fromVar,
			)
			toStage := fmt.Sprintf(
				"%s | where type =~ %s | project %s = pack_all() | mv-expand ancestor = %s.properties.managementGroupAncestorsChain | extend __toKey = tolower(tostring(ancestor.name)) | where isnotempty(__toKey)",
				TableFor(SubscriptionType), kqlStringLiteral(SubscriptionType), toVar, toVar,
			)
			return fmt.Sprintf("%s | join kind=inner (%s) on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey, ancestor",
				fromStage, toStage)
		},
	}
}

var subnetToVnetRule = relationshipRule{
	FromType: "Microsoft.Network/virtualNetworks/subnets",
	ToType:   "Microsoft.Network/virtualNetworks",
	Compile: func(fromVar, toVar string) string {
		fromStage := fmt.Sprintf(
			`Resources | where type =~ %s | project %s = pack_all() | extend __fromKey = substring(tostring(%s.id), 0, indexof(tostring(%s.id), "/subnets/"))`,
			kqlStringLiteral("Microsoft.Network/virtualNetworks/subnets"), fromVar, fromVar, fromVar,
		)
		toStage := fmt.Sprintf(
			"Resources | where type =~ %s | project %s = pack_all() | extend __toKey = tostring(%s.id)",
			kqlStringLiteral("Microsoft.Network/virtualNetworks"), toVar, toVar,
		)
		return fmt.Sprintf("%s | join kind=inner (%s) on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey",
			fromStage, toStage)
	},
}

var aksToVnetRule = relationshipRule{
	FromType: "Microsoft.ContainerService/managedClusters",
	ToType:   "Microsoft.Network/virtualNetworks",
	Compile: func(fromVar, toVar string) string {
		fromStage := fmt.Sprintf(
			"Resources | where type =~ %s | project %s = pack_all() | mv-expand pool = %s.properties.agentPoolProfiles | extend __aksSubnetKey = tostring(pool.vnetSubnetID) | where isnotempty(__aksSubnetKey)",
			kqlStringLiteral("Microsoft.ContainerService/managedClusters"), fromVar, fromVar,
		)
		subnetStage := `Resources | where type =~ 'Microsoft.Network/virtualNetworks/subnets' | extend __subnetKey2 = id, __subnetVnetKey = substring(id, 0, indexof(id, "/subnets/")) | project __subnetKey2, __subnetVnetKey`
		toStage := fmt.Sprintf(
			"Resources | where type =~ %s | project %s = pack_all() | extend __toKey = tostring(%s.id)",
			kqlStringLiteral("Microsoft.Network/virtualNetworks"), toVar, toVar,
		)
		return fmt.Sprintf(
			"%s | join kind=inner (%s) on $left.__aksSubnetKey == $right.__subnetKey2 | join kind=inner (%s) on $left.__subnetVnetKey == $right.__toKey | project-away __aksSubnetKey, __subnetKey2, __subnetVnetKey, __toKey, pool",
			fromStage, subnetStage, toStage,
		)
	},
}

var relationshipTable = []relationshipRule{
	joinRule("Microsoft.Compute/virtualMachines", "Microsoft.Network/networkInterfaces",
		"properties.networkProfile.networkInterfaces", true),
	joinRule("Microsoft.Compute/virtualMachines", "Microsoft.Compute/disks",
		"properties.storageProfile.osDisk.managedDisk", false),
	joinRuleNested("Microsoft.Network/networkInterfaces", "Microsoft.Network/virtualNetworks/subnets",
		"properties.ipConfigurations", "properties.subnet.id"),
	joinRuleNested("Microsoft.Network/networkInterfaces", "Microsoft.Network/publicIPAddresses",
		"properties.ipConfigurations", "properties.publicIPAddress.id"),
	subnetToVnetRule,
	aksToVnetRule,
}

// findRelationshipRule looks up a rule by an unordered pair of canonical types.
// aIsFrom reports whether typeA matches the rule's own FromType (true) or ToType
// (false) — the caller uses this to know which variable to pass as fromVar.
func findRelationshipRule(typeA, typeB string) (rule relationshipRule, aIsFrom bool, ok bool) {
	for _, r := range relationshipTable {
		if r.FromType == typeA && r.ToType == typeB {
			return r, true, true
		}
		if r.FromType == typeB && r.ToType == typeA {
			return r, false, true
		}
	}
	return relationshipRule{}, false, false
}

// compileRelationship resolves both node kinds and compiles the join between
// them, in whichever direction the matching table entry expects.
func compileRelationship(ctx context.Context, leftVar, leftKind, rightVar, rightKind string, resolver ResourceTypeResolver) (string, error) {
	leftType, err := resolver.ResolveResourceType(ctx, leftKind)
	if err != nil {
		return "", fmt.Errorf("resolving resource kind %q: %w", leftKind, err)
	}
	rightType, err := resolver.ResolveResourceType(ctx, rightKind)
	if err != nil {
		return "", fmt.Errorf("resolving resource kind %q: %w", rightKind, err)
	}

	leftIsMG := strings.EqualFold(leftType, ManagementGroupType)
	rightIsMG := strings.EqualFold(rightType, ManagementGroupType)
	leftIsSub := strings.EqualFold(leftType, SubscriptionType)
	rightIsSub := strings.EqualFold(rightType, SubscriptionType)
	leftIsRG := strings.EqualFold(leftType, ResourceGroupType)
	rightIsRG := strings.EqualFold(rightType, ResourceGroupType)

	// Management group only relates to a subscription (a direct or transitive member) --
	// skipping straight to a resource group or a plain resource isn't supported.
	if leftIsMG || rightIsMG {
		if leftIsMG && rightIsMG {
			return "", fmt.Errorf("a management group cannot contain another management group")
		}
		if leftIsMG && rightIsSub {
			return managementGroupContainsSubscriptionRule().Compile(leftVar, rightVar), nil
		}
		if rightIsMG && leftIsSub {
			return managementGroupContainsSubscriptionRule().Compile(rightVar, leftVar), nil
		}
		otherKind := rightKind
		if rightIsMG {
			otherKind = leftKind
		}
		return "", fmt.Errorf("a management group only relates to a subscription, not %q", otherKind)
	}

	if leftIsSub && rightIsSub {
		return "", fmt.Errorf("a subscription cannot contain another subscription")
	}
	if leftIsSub {
		return subscriptionContainsRule(rightType).Compile(leftVar, rightVar), nil
	}
	if rightIsSub {
		return subscriptionContainsRule(leftType).Compile(rightVar, leftVar), nil
	}

	if leftIsRG && rightIsRG {
		return "", fmt.Errorf("a resource group cannot contain another resource group")
	}
	if leftIsRG {
		return resourceGroupContainsRule(rightType).Compile(leftVar, rightVar), nil
	}
	if rightIsRG {
		return resourceGroupContainsRule(leftType).Compile(rightVar, leftVar), nil
	}

	rule, leftIsFrom, ok := findRelationshipRule(leftType, rightType)
	if !ok {
		return "", fmt.Errorf("no known relationship between %q and %q — supported pairs: vm<->nic, vm<->disk, nic<->subnet, nic<->publicip, subnet<->vnet, aks<->vnet, resourcegroup<->(any kind, via CONTAINS), subscription<->(any kind, via CONTAINS), managementgroup<->subscription", leftKind, rightKind)
	}
	if leftIsFrom {
		return rule.Compile(leftVar, rightVar), nil
	}
	return rule.Compile(rightVar, leftVar), nil
}
