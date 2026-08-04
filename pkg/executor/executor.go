package executor

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/TrimTechBr/cyphercloud/pkg/compiler/kql"
	"github.com/TrimTechBr/cyphercloud/pkg/config"
	"github.com/TrimTechBr/cyphercloud/pkg/core"
	"github.com/TrimTechBr/cyphercloud/pkg/provider"
)

// Executor orchestrates one CLI/session's queries: resolve scope, compile, execute, shape
// results. Constructed once per CLI invocation or shell session -- never a process-wide
// singleton.
type Executor struct {
	provider      provider.Provider
	profileConfig config.ProfileConfig
}

func New(p provider.Provider, profileConfig config.ProfileConfig) *Executor {
	return &Executor{provider: p, profileConfig: profileConfig}
}

// Execute parses nothing itself -- ast is already parsed (via core.ParseQuery) by the caller.
func (e *Executor) Execute(ctx context.Context, ast *core.Expression) (core.QueryResult, error) {
	querier, ok := e.provider.(provider.NativeGraphQuerier)
	if !ok {
		return core.QueryResult{}, fmt.Errorf("provider does not support query execution")
	}

	discovered, err := e.provider.ListScopes(ctx)
	if err != nil {
		return core.QueryResult{}, fmt.Errorf("listing accessible scopes: %w", err)
	}
	scope, err := config.ResolveScope(discovered, e.profileConfig, ast.Contexts)
	if err != nil {
		return core.QueryResult{}, fmt.Errorf("resolving scope: %w", err)
	}

	compiled, shape, err := kql.Compile(ctx, ast, scope, e.provider)
	if err != nil {
		return core.QueryResult{}, fmt.Errorf("compiling query: %w", err)
	}

	result, err := querier.NativeQuery(ctx, compiled)
	if err != nil {
		return core.QueryResult{}, fmt.Errorf("executing query: %w", err)
	}

	return buildQueryResult(result, shape), nil
}

// GetResourceProperties fetches one resource's full properties by kind and full Azure resource
// ID, for the web UI's node-click detail view. Unlike Execute, this bypasses the Cypher/AST
// compilation path entirely -- it's a single-resource lookup, not a graph query -- but reuses
// the same scope-resolution and NativeQuery execution.
func (e *Executor) GetResourceProperties(ctx context.Context, kind, id string) (json.RawMessage, error) {
	querier, ok := e.provider.(provider.NativeGraphQuerier)
	if !ok {
		return nil, fmt.Errorf("provider does not support query execution")
	}

	canonicalType, err := e.provider.ResolveResourceType(ctx, kind)
	if err != nil {
		return nil, fmt.Errorf("resolving resource kind %q: %w", kind, err)
	}

	discovered, err := e.provider.ListScopes(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing accessible scopes: %w", err)
	}
	scope, err := config.ResolveScope(discovered, e.profileConfig, nil)
	if err != nil {
		return nil, fmt.Errorf("resolving scope: %w", err)
	}

	raw := fmt.Sprintf("%s | where type =~ %s | where id =~ %s | project properties = pack_all()",
		kql.TableFor(canonicalType), kql.StringLiteral(canonicalType), kql.StringLiteral(id))

	result, err := querier.NativeQuery(ctx, provider.CompiledQuery{Raw: raw, Scope: scope})
	if err != nil {
		return nil, fmt.Errorf("executing query: %w", err)
	}
	if len(result.Rows) == 0 {
		return nil, fmt.Errorf("resource %q not found", id)
	}

	props, ok := result.Rows[0]["properties"]
	if !ok {
		return nil, fmt.Errorf("unexpected result shape: missing properties column")
	}
	return json.Marshal(props)
}
