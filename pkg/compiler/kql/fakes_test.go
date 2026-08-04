package kql

import (
	"context"
	"fmt"
)

// fakeResolver is the shared ResourceTypeResolver test double for this package.
type fakeResolver struct {
	types map[string]string
	err   error
}

func (f *fakeResolver) ResolveResourceType(ctx context.Context, kind string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	t, ok := f.types[kind]
	if !ok {
		return "", fmt.Errorf("fakeResolver: unknown kind %q", kind)
	}
	return t, nil
}

// newFakeResolverWithRG creates a fakeResolver that includes the resource group,
// subscription and management group container types.
func newFakeResolverWithRG() *fakeResolver {
	return &fakeResolver{types: map[string]string{
		"resourcegroup":   ResourceGroupType,
		"subscription":    SubscriptionType,
		"managementgroup": ManagementGroupType,
		"vm":              "Microsoft.Compute/virtualMachines",
		"nic":             "Microsoft.Network/networkInterfaces",
		"disk":            "Microsoft.Compute/disks",
		"subnet":          "Microsoft.Network/virtualNetworks/subnets",
		"publicip":        "Microsoft.Network/publicIPAddresses",
		"vnet":            "Microsoft.Network/virtualNetworks",
		"aks":             "Microsoft.ContainerService/managedClusters",
	}}
}

var errFakeResolve = fmt.Errorf("fakeResolver: forced error")
