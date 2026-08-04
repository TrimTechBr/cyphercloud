package executor

import (
	"context"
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
