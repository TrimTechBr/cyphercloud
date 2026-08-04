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
func Compile(ctx context.Context, ast *core.Expression, scope provider.Scope, resolver ResourceTypeResolver) (provider.CompiledQuery, QueryShape, error) {
	var matchClause *core.MatchClause
	var returnClause *core.ReturnClause

	for _, clause := range ast.Clauses {
		switch c := clause.(type) {
		case *core.MatchClause:
			if matchClause != nil {
				return provider.CompiledQuery{}, QueryShape{}, fmt.Errorf("unsupported query shape: multiple MATCH clauses")
			}
			matchClause = c
		case *core.ReturnClause:
			if returnClause != nil {
				return provider.CompiledQuery{}, QueryShape{}, fmt.Errorf("unsupported query shape: multiple RETURN clauses")
			}
			returnClause = c
		case *core.CreateClause:
			return provider.CompiledQuery{}, QueryShape{}, fmt.Errorf("CypherCloud is read-only: CREATE is not supported")
		case *core.SetClause:
			return provider.CompiledQuery{}, QueryShape{}, fmt.Errorf("CypherCloud is read-only: SET is not supported")
		case *core.DeleteClause:
			return provider.CompiledQuery{}, QueryShape{}, fmt.Errorf("CypherCloud is read-only: DELETE is not supported")
		default:
			return provider.CompiledQuery{}, QueryShape{}, fmt.Errorf("unsupported clause type %T", clause)
		}
	}

	if matchClause == nil || returnClause == nil {
		return provider.CompiledQuery{}, QueryShape{}, fmt.Errorf("unsupported query shape: a compilable query needs exactly one MATCH and one RETURN clause")
	}

	matchStage, shape, err := compileMatchClause(ctx, matchClause, resolver)
	if err != nil {
		return provider.CompiledQuery{}, QueryShape{}, err
	}

	returnNodes := shape.Nodes
	hasAggregate := false
	for _, item := range returnClause.Items {
		if item.Aggregate != "" {
			hasAggregate = true
			break
		}
	}
	if hasAggregate {
		returnNodes = nil
		shape = QueryShape{}
	}

	returnResult, err := compileReturnClause(returnClause, returnNodes)
	if err != nil {
		return provider.CompiledQuery{}, QueryShape{}, err
	}

	raw := matchStage
	if returnResult.Stage != "" {
		raw = raw + " | " + returnResult.Stage
	}

	return provider.CompiledQuery{Raw: raw, Scope: scope, Skip: returnResult.Skip, Limit: returnResult.Limit}, shape, nil
}

// compileMatchClause compiles the MATCH clause's node/relationship pattern,
// its inline node properties, and its ExtraFilters (WHERE) into the leading
// KQL pipeline text (everything before RETURN's stage).
func compileMatchClause(ctx context.Context, mc *core.MatchClause, resolver ResourceTypeResolver) (string, QueryShape, error) {
	var baseStage string
	var shape QueryShape

	switch {
	case len(mc.Nodes) == 1 && len(mc.Relationships) == 0:
		node := mc.Nodes[0]
		stage, err := compileNodeStage(ctx, node.ResourceProperties.Name, node.ResourceProperties.Kind, resolver)
		if err != nil {
			return "", QueryShape{}, err
		}
		baseStage = stage

		kind := ""
		if node.ResourceProperties.Kind != "" {
			canonical, err := resolver.ResolveResourceType(ctx, node.ResourceProperties.Kind)
			if err != nil {
				return "", QueryShape{}, err
			}
			kind = canonical
		}
		shape.Nodes = []NodeShape{{Variable: node.ResourceProperties.Name, Kind: kind}}

	case len(mc.Nodes) == 2 && len(mc.Relationships) == 1:
		rel := mc.Relationships[0]
		left := rel.LeftNode.ResourceProperties
		right := rel.RightNode.ResourceProperties
		stage, err := compileRelationship(ctx, left.Name, left.Kind, right.Name, right.Kind, resolver)
		if err != nil {
			return "", QueryShape{}, err
		}
		baseStage = stage

		// compileRelationship above already succeeded, which means both kinds
		// resolved successfully -- safe to resolve them again here for the shape
		// (a cheap, pure lookup, not a network call).
		leftType, err := resolver.ResolveResourceType(ctx, left.Kind)
		if err != nil {
			return "", QueryShape{}, err
		}
		rightType, err := resolver.ResolveResourceType(ctx, right.Kind)
		if err != nil {
			return "", QueryShape{}, err
		}
		shape.Nodes = []NodeShape{
			{Variable: left.Name, Kind: leftType},
			{Variable: right.Name, Kind: rightType},
		}
		shape.Relationships = []RelationshipShape{
			{FromVariable: left.Name, ToVariable: right.Name, Kind: rel.ResourceProperties.Kind},
		}

	default:
		return "", QueryShape{}, fmt.Errorf("unsupported query shape: MATCH must have exactly one node with no relationships, or exactly two nodes joined by exactly one relationship (got %d nodes, %d relationships)", len(mc.Nodes), len(mc.Relationships))
	}

	var filterStages []string
	for _, node := range mc.Nodes {
		if node.ResourceProperties.Properties == nil {
			continue
		}
		for _, prop := range node.ResourceProperties.Properties.PropertyList {
			predicate, err := compileInlineProperty(node.ResourceProperties.Name, prop)
			if err != nil {
				return "", QueryShape{}, err
			}
			filterStages = append(filterStages, "where "+predicate)
		}
	}

	for _, filter := range mc.ExtraFilters {
		switch filter.Type {
		case "KeyValuePair":
			predicate, err := compileKeyValuePair(filter.KeyValuePair)
			if err != nil {
				return "", QueryShape{}, err
			}
			filterStages = append(filterStages, "where "+predicate)
		case "SubMatch":
			return "", QueryShape{}, fmt.Errorf("nested relationship patterns in WHERE (SubMatch) are not yet supported")
		default:
			return "", QueryShape{}, fmt.Errorf("unknown filter type %q", filter.Type)
		}
	}

	stages := append([]string{baseStage}, filterStages...)
	return strings.Join(stages, " | "), shape, nil
}
