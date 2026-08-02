package azure

import (
	"context"
	"fmt"

	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/resourcegraph/armresourcegraph"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/subscription/armsubscription"
)

type resourceGraphClient interface {
	Resources(ctx context.Context, query armresourcegraph.QueryRequest, options *armresourcegraph.ClientResourcesOptions) (armresourcegraph.ClientResourcesResponse, error)
}

type subscriptionsClient interface {
	ListSubscriptions(ctx context.Context) ([]*armsubscription.Subscription, error)
}

type subscriptionsClientAdapter struct {
	client *armsubscription.SubscriptionsClient
}

func (a *subscriptionsClientAdapter) ListSubscriptions(ctx context.Context) ([]*armsubscription.Subscription, error) {
	var subs []*armsubscription.Subscription
	pager := a.client.NewListPager(nil)
	for pager.More() {
		page, err := pager.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("listing subscriptions: %w", err)
		}
		subs = append(subs, page.Value...)
	}
	return subs, nil
}
