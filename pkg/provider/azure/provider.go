// Package azure implements provider.Provider and provider.NativeGraphQuerier
// against Azure Resource Graph and the Azure Subscriptions API.
package azure

import (
	"fmt"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/resourcegraph/armresourcegraph"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/subscription/armsubscription"

	"github.com/TrimTechBr/cyphercloud/pkg/provider"
)

type Provider struct {
	resourceGraph resourceGraphClient
	subscriptions subscriptionsClient
}

func New() (*Provider, error) {
	cred, err := azidentity.NewDefaultAzureCredential(nil)
	if err != nil {
		return nil, fmt.Errorf("resolving Azure credential: %w", err)
	}
	rgClient, err := armresourcegraph.NewClient(cred, nil)
	if err != nil {
		return nil, fmt.Errorf("creating Resource Graph client: %w", err)
	}
	subClient, err := armsubscription.NewSubscriptionsClient(cred, nil)
	if err != nil {
		return nil, fmt.Errorf("creating Subscriptions client: %w", err)
	}
	return &Provider{
		resourceGraph: rgClient,
		subscriptions: &subscriptionsClientAdapter{client: subClient},
	}, nil
}

var (
	_ provider.Provider           = (*Provider)(nil)
	_ provider.NativeGraphQuerier = (*Provider)(nil)
)
