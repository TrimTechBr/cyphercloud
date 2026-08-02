package azure

import (
	"context"

	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/resourcegraph/armresourcegraph"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/subscription/armsubscription"
)

type fakeResourceGraphClient struct {
	resp      armresourcegraph.ClientResourcesResponse
	err       error
	lastQuery armresourcegraph.QueryRequest
}

func (f *fakeResourceGraphClient) Resources(ctx context.Context, query armresourcegraph.QueryRequest, options *armresourcegraph.ClientResourcesOptions) (armresourcegraph.ClientResourcesResponse, error) {
	f.lastQuery = query
	return f.resp, f.err
}

type fakeSubscriptionsClient struct {
	subs []*armsubscription.Subscription
	err  error
}

func (f *fakeSubscriptionsClient) ListSubscriptions(ctx context.Context) ([]*armsubscription.Subscription, error) {
	return f.subs, f.err
}
