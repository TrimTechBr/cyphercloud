package azure

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/resourcegraph/armresourcegraph"

	"github.com/TrimTechBr/cyphercloud/pkg/compiler/kql"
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
		Options:       queryRequestOptions(query),
	}, nil)
	if err != nil {
		return provider.QueryResult{}, fmt.Errorf("querying Azure Resource Graph: %w", err)
	}
	if resp.ResultTruncated != nil && *resp.ResultTruncated == armresourcegraph.ResultTruncatedTrue {
		return provider.QueryResult{}, fmt.Errorf("Resource Graph result truncated (more than %d matching resources) — narrow the query", derefInt64(resp.Count))
	}
	rows, err := toRows(resp.Data)
	if err != nil {
		return provider.QueryResult{}, fmt.Errorf("parsing Resource Graph response: %w", err)
	}
	return provider.QueryResult{Rows: rows}, nil
}

// queryRequestOptions builds the ARG request options carrying Skip/Limit, or nil if
// neither is set (armresourcegraph.QueryRequest.Options is optional).
func queryRequestOptions(query provider.CompiledQuery) *armresourcegraph.QueryRequestOptions {
	if query.Skip == nil && query.Limit == nil {
		return nil
	}
	options := &armresourcegraph.QueryRequestOptions{}
	if query.Skip != nil {
		skip := int32(*query.Skip)
		options.Skip = &skip
	}
	if query.Limit != nil {
		top := int32(*query.Limit)
		options.Top = &top
	}
	return options
}

func (p *Provider) ListResources(ctx context.Context, resourceType string, scope provider.Scope) ([]provider.ResourceRef, error) {
	raw := fmt.Sprintf("%s | where type =~ %s", kql.TableFor(resourceType), kqlStringLiteral(resourceType))
	result, err := p.NativeQuery(ctx, provider.CompiledQuery{Raw: raw, Scope: scope})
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

// kqlStringLiteral escapes a value for safe embedding in a KQL string literal.
// resourceType is NOT validated before reaching here — ResolveResourceType's
// slash-passthrough branch accepts any string containing "/" unvalidated, and
// ListResources is a public interface method any caller can invoke directly — so
// this must be a correct, general-purpose escape, not one that assumes a narrow
// input shape. Backslashes are escaped before quotes so the two replacements don't
// interact (escaping a quote first would introduce a fresh backslash that a
// naive second pass over backslashes would then double-escape).
func kqlStringLiteral(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}

func derefInt64(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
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
