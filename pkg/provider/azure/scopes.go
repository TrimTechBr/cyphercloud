package azure

import (
	"context"
	"fmt"

	"github.com/TrimTechBr/cyphercloud/pkg/provider"
)

func (p *Provider) ListScopes(ctx context.Context) ([]provider.ScopeInfo, error) {
	subs, err := p.subscriptions.ListSubscriptions(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing Azure subscriptions: %w", err)
	}
	scopes := make([]provider.ScopeInfo, 0, len(subs))
	for _, s := range subs {
		if s.SubscriptionID == nil {
			continue
		}
		id := *s.SubscriptionID
		name := id
		if s.DisplayName != nil {
			name = *s.DisplayName
		}
		scopes = append(scopes, provider.ScopeInfo{ID: id, DisplayName: name})
	}
	return scopes, nil
}
