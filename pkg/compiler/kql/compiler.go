package kql

import (
	"context"
	"fmt"
	"strings"

	"github.com/TrimTechBr/cyphercloud/pkg/core"
	"github.com/TrimTechBr/cyphercloud/pkg/provider"
)

// Compile walks a parsed Cypher-like AST and produces the KQL query text a
// NativeGraphQuerier (e.g. the Azure provider) can execute. scope is passed
// through unchanged — Compile makes no decisions about which subscriptions a
// query runs against.
func Compile(ctx context.Context, ast *core.Expression, scope provider.Scope, resolver ResourceTypeResolver) (provider.CompiledQuery, error) {
	var matchClause *core.MatchClause
	var returnClause *core.ReturnClause

	for _, clause := range ast.Clauses {
		switch c := clause.(type) {
		case *core.MatchClause:
			if matchClause != nil {
				return provider.CompiledQuery{}, fmt.Errorf("unsupported query shape: multiple MATCH clauses")
			}
			matchClause = c
		case *core.ReturnClause:
			if returnClause != nil {
				return provider.CompiledQuery{}, fmt.Errorf("unsupported query shape: multiple RETURN clauses")
			}
			returnClause = c
		case *core.CreateClause:
			return provider.CompiledQuery{}, fmt.Errorf("CypherCloud is read-only: CREATE is not supported")
		case *core.SetClause:
			return provider.CompiledQuery{}, fmt.Errorf("CypherCloud is read-only: SET is not supported")
		case *core.DeleteClause:
			return provider.CompiledQuery{}, fmt.Errorf("CypherCloud is read-only: DELETE is not supported")
		default:
			return provider.CompiledQuery{}, fmt.Errorf("unsupported clause type %T", clause)
		}
	}

	if matchClause == nil || returnClause == nil {
		return provider.CompiledQuery{}, fmt.Errorf("unsupported query shape: a compilable query needs exactly one MATCH and one RETURN clause")
	}

	matchStage, err := compileMatchClause(ctx, matchClause, resolver)
	if err != nil {
		return provider.CompiledQuery{}, err
	}

	returnResult, err := compileReturnClause(returnClause)
	if err != nil {
		return provider.CompiledQuery{}, err
	}

	raw := matchStage
	if returnResult.Stage != "" {
		raw = raw + " | " + returnResult.Stage
	}

	return provider.CompiledQuery{Raw: raw, Scope: scope, Skip: returnResult.Skip, Limit: returnResult.Limit}, nil
}

// compileMatchClause compiles the MATCH clause's node/relationship pattern,
// its inline node properties, and its ExtraFilters (WHERE) into the leading
// KQL pipeline text (everything before RETURN's stage).
func compileMatchClause(ctx context.Context, mc *core.MatchClause, resolver ResourceTypeResolver) (string, error) {
	var baseStage string

	switch {
	case len(mc.Nodes) == 1 && len(mc.Relationships) == 0:
		node := mc.Nodes[0]
		stage, err := compileNodeStage(ctx, node.ResourceProperties.Name, node.ResourceProperties.Kind, resolver)
		if err != nil {
			return "", err
		}
		baseStage = stage
	case len(mc.Nodes) == 2 && len(mc.Relationships) == 1:
		rel := mc.Relationships[0]
		left := rel.LeftNode.ResourceProperties
		right := rel.RightNode.ResourceProperties
		stage, err := compileRelationship(ctx, left.Name, left.Kind, right.Name, right.Kind, resolver)
		if err != nil {
			return "", err
		}
		baseStage = stage
	default:
		return "", fmt.Errorf("unsupported query shape: MATCH must have exactly one node with no relationships, or exactly two nodes joined by exactly one relationship (got %d nodes, %d relationships)", len(mc.Nodes), len(mc.Relationships))
	}

	var filterStages []string
	for _, node := range mc.Nodes {
		if node.ResourceProperties.Properties == nil {
			continue
		}
		for _, prop := range node.ResourceProperties.Properties.PropertyList {
			predicate, err := compileInlineProperty(node.ResourceProperties.Name, prop)
			if err != nil {
				return "", err
			}
			filterStages = append(filterStages, "where "+predicate)
		}
	}

	for _, filter := range mc.ExtraFilters {
		switch filter.Type {
		case "KeyValuePair":
			predicate, err := compileKeyValuePair(filter.KeyValuePair)
			if err != nil {
				return "", err
			}
			filterStages = append(filterStages, "where "+predicate)
		case "SubMatch":
			return "", fmt.Errorf("nested relationship patterns in WHERE (SubMatch) are not yet supported")
		default:
			return "", fmt.Errorf("unknown filter type %q", filter.Type)
		}
	}

	stages := append([]string{baseStage}, filterStages...)
	return strings.Join(stages, " | "), nil
}
