package kql

import (
	"context"
	"strings"
	"testing"
)

func vmNicResolver() *fakeResolver {
	return &fakeResolver{types: map[string]string{
		"vm":       "Microsoft.Compute/virtualMachines",
		"nic":      "Microsoft.Network/networkInterfaces",
		"disk":     "Microsoft.Compute/disks",
		"subnet":   "Microsoft.Network/virtualNetworks/subnets",
		"publicip": "Microsoft.Network/publicIPAddresses",
		"vnet":     "Microsoft.Network/virtualNetworks",
		"aks":      "Microsoft.ContainerService/managedClusters",
	}}
}

func TestCompileRelationship_VmToNic(t *testing.T) {
	got, err := compileRelationship(context.Background(), "v", "vm", "n", "nic", vmNicResolver())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Resources | where type =~ 'Microsoft.Compute/virtualMachines' | project v = pack_all() | mv-expand ref = v.properties.networkProfile.networkInterfaces | extend __fromKey = tostring(ref.id) | join kind=inner (Resources | where type =~ 'Microsoft.Network/networkInterfaces' | project n = pack_all() | extend __toKey = tostring(n.id)) on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey, ref"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestCompileRelationship_VmToDisk(t *testing.T) {
	got, err := compileRelationship(context.Background(), "v", "vm", "d", "disk", vmNicResolver())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Resources | where type =~ 'Microsoft.Compute/virtualMachines' | project v = pack_all() | extend __fromKey = tostring(v.properties.storageProfile.osDisk.managedDisk.id) | join kind=inner (Resources | where type =~ 'Microsoft.Compute/disks' | project d = pack_all() | extend __toKey = tostring(d.id)) on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestCompileRelationship_NicToSubnet(t *testing.T) {
	got, err := compileRelationship(context.Background(), "n", "nic", "s", "subnet", vmNicResolver())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Resources | where type =~ 'Microsoft.Network/networkInterfaces' | project n = pack_all() | mv-expand item = n.properties.ipConfigurations | extend __fromKey = tostring(item.properties.subnet.id) | where isnotempty(__fromKey) | join kind=inner (Resources | where type =~ 'Microsoft.Network/virtualNetworks/subnets' | project s = pack_all() | extend __toKey = tostring(s.id)) on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey, item"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestCompileRelationship_NicToPublicIP(t *testing.T) {
	got, err := compileRelationship(context.Background(), "n", "nic", "p", "publicip", vmNicResolver())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Resources | where type =~ 'Microsoft.Network/networkInterfaces' | project n = pack_all() | mv-expand item = n.properties.ipConfigurations | extend __fromKey = tostring(item.properties.publicIPAddress.id) | where isnotempty(__fromKey) | join kind=inner (Resources | where type =~ 'Microsoft.Network/publicIPAddresses' | project p = pack_all() | extend __toKey = tostring(p.id)) on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey, item"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestCompileRelationship_SubnetToVnet(t *testing.T) {
	got, err := compileRelationship(context.Background(), "s", "subnet", "v", "vnet", vmNicResolver())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := `Resources | where type =~ 'Microsoft.Network/virtualNetworks/subnets' | project s = pack_all() | extend __fromKey = substring(tostring(s.id), 0, indexof(tostring(s.id), "/subnets/")) | join kind=inner (Resources | where type =~ 'Microsoft.Network/virtualNetworks' | project v = pack_all() | extend __toKey = tostring(v.id)) on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey`
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestCompileRelationship_AksToVnet(t *testing.T) {
	got, err := compileRelationship(context.Background(), "a", "aks", "v", "vnet", vmNicResolver())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := `Resources | where type =~ 'Microsoft.ContainerService/managedClusters' | project a = pack_all() | mv-expand pool = a.properties.agentPoolProfiles | extend __aksSubnetKey = tostring(pool.vnetSubnetID) | where isnotempty(__aksSubnetKey) | join kind=inner (Resources | where type =~ 'Microsoft.Network/virtualNetworks/subnets' | extend __subnetKey2 = id, __subnetVnetKey = substring(id, 0, indexof(id, "/subnets/")) | project __subnetKey2, __subnetVnetKey) on $left.__aksSubnetKey == $right.__subnetKey2 | join kind=inner (Resources | where type =~ 'Microsoft.Network/virtualNetworks' | project v = pack_all() | extend __toKey = tostring(v.id)) on $left.__subnetVnetKey == $right.__toKey | project-away __aksSubnetKey, __subnetKey2, __subnetVnetKey, __toKey, pool`
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestCompileRelationship_ReversedOrderStillMatches(t *testing.T) {
	// (n:nic)-[:X]->(v:vm) — nic first, vm second — must compile the SAME
	// underlying vm->nic rule, with the vm side correctly treated as "from".
	got, err := compileRelationship(context.Background(), "n", "nic", "v", "vm", vmNicResolver())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Resources | where type =~ 'Microsoft.Compute/virtualMachines' | project v = pack_all() | mv-expand ref = v.properties.networkProfile.networkInterfaces | extend __fromKey = tostring(ref.id) | join kind=inner (Resources | where type =~ 'Microsoft.Network/networkInterfaces' | project n = pack_all() | extend __toKey = tostring(n.id)) on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey, ref"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestCompileRelationship_UnknownPair(t *testing.T) {
	_, err := compileRelationship(context.Background(), "v", "vm", "aks", "aks", vmNicResolver())
	if err == nil {
		t.Fatal("expected error for an unmapped relationship pair, got nil")
	}
}

func TestCompileRelationship_ResolveErrorPropagates(t *testing.T) {
	resolver := &fakeResolver{err: errFakeResolve}
	_, err := compileRelationship(context.Background(), "v", "vm", "n", "nic", resolver)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestCompileRelationship_ResourceGroupContainsVM(t *testing.T) {
	got, err := compileRelationship(context.Background(), "rg", "resourcegroup", "v", "vm", newFakeResolverWithRG())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "ResourceContainers | where type =~ 'Microsoft.Resources/subscriptions/resourceGroups' | project rg = pack_all() | extend __fromKey = tolower(tostring(rg.name))" +
		" | join kind=inner (Resources | where type =~ 'Microsoft.Compute/virtualMachines' | project v = pack_all() | extend __toKey = tolower(tostring(v.resourceGroup)))" +
		" on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestCompileRelationship_VMContainsResourceGroup_SameJoinRegardlessOfSideOrder(t *testing.T) {
	// MATCH (v:vm)-[:CONTAINS]->(rg:resourcegroup) must compile to the same shape as the
	// reverse order, just with fromVar/toVar swapped to match which variable the user put on
	// which side -- CONTAINS direction is always resourcegroup -> other, regardless of which
	// side of the arrow the user wrote it on (matching this project's existing convention that
	// relationship compilation is label/direction-independent).
	got, err := compileRelationship(context.Background(), "v", "vm", "rg", "resourcegroup", newFakeResolverWithRG())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "ResourceContainers | where type =~ 'Microsoft.Resources/subscriptions/resourceGroups' | project rg = pack_all() | extend __fromKey = tolower(tostring(rg.name))" +
		" | join kind=inner (Resources | where type =~ 'Microsoft.Compute/virtualMachines' | project v = pack_all() | extend __toKey = tolower(tostring(v.resourceGroup)))" +
		" on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestCompileRelationship_ResourceGroupToResourceGroup_Errors(t *testing.T) {
	_, err := compileRelationship(context.Background(), "rg1", "resourcegroup", "rg2", "resourcegroup", newFakeResolverWithRG())
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
}

func TestCompileRelationship_SubscriptionContainsVM(t *testing.T) {
	got, err := compileRelationship(context.Background(), "s", "subscription", "v", "vm", newFakeResolverWithRG())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "ResourceContainers | where type =~ 'Microsoft.Resources/subscriptions' | project s = pack_all() | extend __fromKey = tolower(tostring(s.subscriptionId))" +
		" | join kind=inner (Resources | where type =~ 'Microsoft.Compute/virtualMachines' | project v = pack_all() | extend __toKey = tolower(tostring(v.subscriptionId)))" +
		" on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestCompileRelationship_SubscriptionContainsResourceGroup(t *testing.T) {
	got, err := compileRelationship(context.Background(), "s", "subscription", "rg", "resourcegroup", newFakeResolverWithRG())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "ResourceContainers | where type =~ 'Microsoft.Resources/subscriptions' | project s = pack_all() | extend __fromKey = tolower(tostring(s.subscriptionId))" +
		" | join kind=inner (ResourceContainers | where type =~ 'Microsoft.Resources/subscriptions/resourceGroups' | project rg = pack_all() | extend __toKey = tolower(tostring(rg.subscriptionId)))" +
		" on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestCompileRelationship_SubscriptionToSubscription_Errors(t *testing.T) {
	_, err := compileRelationship(context.Background(), "s1", "subscription", "s2", "subscription", newFakeResolverWithRG())
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
}

func TestCompileRelationship_ManagementGroupContainsSubscription(t *testing.T) {
	got, err := compileRelationship(context.Background(), "mg", "managementgroup", "s", "subscription", newFakeResolverWithRG())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "ResourceContainers | where type =~ 'Microsoft.Management/managementGroups' | project mg = pack_all() | extend __fromKey = tolower(tostring(mg.name))" +
		" | join kind=inner (ResourceContainers | where type =~ 'Microsoft.Resources/subscriptions' | project s = pack_all() | mv-expand ancestor = s.properties.managementGroupAncestorsChain | extend __toKey = tolower(tostring(ancestor.name)) | where isnotempty(__toKey))" +
		" on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey, ancestor"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestCompileRelationship_SubscriptionContainsManagementGroup_SameJoinRegardlessOfSideOrder(t *testing.T) {
	got, err := compileRelationship(context.Background(), "s", "subscription", "mg", "managementgroup", newFakeResolverWithRG())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "ResourceContainers | where type =~ 'Microsoft.Management/managementGroups' | project mg = pack_all() | extend __fromKey = tolower(tostring(mg.name))" +
		" | join kind=inner (ResourceContainers | where type =~ 'Microsoft.Resources/subscriptions' | project s = pack_all() | mv-expand ancestor = s.properties.managementGroupAncestorsChain | extend __toKey = tolower(tostring(ancestor.name)) | where isnotempty(__toKey))" +
		" on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey, ancestor"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestCompileRelationship_ManagementGroupToManagementGroup_Errors(t *testing.T) {
	_, err := compileRelationship(context.Background(), "mg1", "managementgroup", "mg2", "managementgroup", newFakeResolverWithRG())
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
}

func TestCompileRelationship_ManagementGroupToVM_Errors(t *testing.T) {
	// A management group only relates to a subscription -- skipping straight to a plain
	// resource (or a resource group) is not a supported pair.
	_, err := compileRelationship(context.Background(), "mg", "managementgroup", "v", "vm", newFakeResolverWithRG())
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
}

func TestCompileRelationship_ExistingPairsUnaffected(t *testing.T) {
	// Regression guard: the resource-group special case must not intercept an ordinary pair.
	got, err := compileRelationship(context.Background(), "v", "vm", "n", "nic", vmNicResolver())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(got, "ResourceContainers") {
		t.Errorf("ordinary vm<->nic relationship must not reference ResourceContainers, got:\n%s", got)
	}
}
