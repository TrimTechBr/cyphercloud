package azure

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/resourcegraph/armresourcegraph"

	"github.com/TrimTechBr/cyphercloud/pkg/provider"
)

func (p *Provider) NativeQuery(ctx context.Context, query provider.CompiledQuery) (provider.QueryResult, error) {
	if len(query.Scope.Contexts) == 0 {
		return provider.QueryResult{}, fmt.Errorf("no subscriptions in scope for this query")
	}
	subs := make([]*string, len(query.Scope.Contexts))
	for i := range query.Scope.Contexts {
		subs[i] = &query.Scope.Contexts[i]
	}
	resp, err := p.resourceGraph.Resources(ctx, armresourcegraph.QueryRequest{
		Query:         &query.Raw,
		Subscriptions: subs,
	}, nil)
	if err != nil {
		return provider.QueryResult{}, fmt.Errorf("querying Azure Resource Graph: %w", err)
	}
	rows, err := toRows(resp.Data)
	if err != nil {
		return provider.QueryResult{}, fmt.Errorf("parsing Resource Graph response: %w", err)
	}
	return provider.QueryResult{Rows: rows}, nil
}

func (p *Provider) ListResources(ctx context.Context, resourceType string, scope provider.Scope) ([]provider.ResourceRef, error) {
	kql := fmt.Sprintf("Resources | where type =~ %s", kqlStringLiteral(resourceType))
	result, err := p.NativeQuery(ctx, provider.CompiledQuery{Raw: kql, Scope: scope})
	if err != nil {
		return nil, err
	}
	refs := make([]provider.ResourceRef, 0, len(result.Rows))
	for _, row := range result.Rows {
		data, err := json.Marshal(row)
		if err != nil {
			return nil, fmt.Errorf("re-encoding resource row: %w", err)
		}
		refs = append(refs, provider.ResourceRef{Type: resourceType, Data: data})
	}
	return refs, nil
}

// kqlStringLiteral escapes a value for safe embedding in a KQL string literal. Even
// though resourceType currently only reaches this function via ResolveResourceType
// (which validates against a known table or requires a "/"), this is a trust-boundary
// crossing (Go string -> query text) and is escaped defensively rather than assumed safe.
func kqlStringLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "\\'") + "'"
}

// toRows normalizes ARG's Data field (an []interface{} of map[string]interface{} rows,
// for the default ObjectArray result format) into the generic Rows shape.
func toRows(data any) ([]map[string]any, error) {
	raw, ok := data.([]any)
	if !ok {
		return nil, fmt.Errorf("unexpected Resource Graph response shape: %T", data)
	}
	rows := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		row, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("unexpected Resource Graph row shape: %T", item)
		}
		rows = append(rows, row)
	}
	return rows, nil
}
