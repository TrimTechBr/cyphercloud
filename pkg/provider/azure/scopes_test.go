package azure

import (
	"context"
	"errors"
	"testing"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/to"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/subscription/armsubscription"
)

func TestListScopes_MapsSubscriptions(t *testing.T) {
	fake := &fakeSubscriptionsClient{
		subs: []*armsubscription.Subscription{
			{
				SubscriptionID: to.Ptr("11111111-1111-1111-1111-111111111111"),
				DisplayName:    to.Ptr("Production"),
			},
			{
				SubscriptionID: to.Ptr("22222222-2222-2222-2222-222222222222"),
				DisplayName:    nil,
			},
		},
	}
	p := &Provider{subscriptions: fake}

	scopes, err := p.ListScopes(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(scopes) != 2 {
		t.Fatalf("got %d scopes, want 2", len(scopes))
	}
	if scopes[0].ID != "11111111-1111-1111-1111-111111111111" || scopes[0].DisplayName != "Production" {
		t.Errorf("scopes[0] = %+v, want ID=11111111-... DisplayName=Production", scopes[0])
	}
	if scopes[1].ID != "22222222-2222-2222-2222-222222222222" || scopes[1].DisplayName != "22222222-2222-2222-2222-222222222222" {
		t.Errorf("scopes[1] = %+v, want DisplayName to fall back to ID", scopes[1])
	}
}

func TestListScopes_SkipsSubscriptionsWithNilID(t *testing.T) {
	fake := &fakeSubscriptionsClient{
		subs: []*armsubscription.Subscription{
			{SubscriptionID: nil, DisplayName: to.Ptr("Orphan")},
		},
	}
	p := &Provider{subscriptions: fake}

	scopes, err := p.ListScopes(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(scopes) != 0 {
		t.Errorf("got %d scopes, want 0", len(scopes))
	}
}

func TestListScopes_PropagatesError(t *testing.T) {
	fake := &fakeSubscriptionsClient{err: errors.New("boom")}
	p := &Provider{subscriptions: fake}

	_, err := p.ListScopes(context.Background())
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
