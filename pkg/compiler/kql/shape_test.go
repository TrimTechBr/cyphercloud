package kql

import (
	"context"
	"testing"

	"github.com/TrimTechBr/cyphercloud/pkg/core"
	"github.com/TrimTechBr/cyphercloud/pkg/provider"
)

func TestCompileReturnClause_InjectsShapeColumnsForSingleNode(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}}
	nodes := []NodeShape{{Variable: "v", Kind: "Microsoft.Compute/virtualMachines"}}
	got, err := compileReturnClause(rc, nodes)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "project v_name = v.name, __shape_v_id = v.id, __shape_v_name = v.name"
	if got.Stage != want {
		t.Errorf("got %q, want %q", got.Stage, want)
	}
}

func TestCompileReturnClause_InjectsShapeColumnsForTwoNodes(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}, {JsonPath: "n.name"}}}
	nodes := []NodeShape{{Variable: "v"}, {Variable: "n"}}
	got, err := compileReturnClause(rc, nodes)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "project v_name = v.name, n_name = n.name, __shape_v_id = v.id, __shape_v_name = v.name, __shape_n_id = n.id, __shape_n_name = n.name"
	if got.Stage != want {
		t.Errorf("got %q, want %q", got.Stage, want)
	}
}

func TestCompileReturnClause_NoShapeColumnsForAggregate(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v", Aggregate: "COUNT"}}}
	nodes := []NodeShape{{Variable: "v"}}
	got, err := compileReturnClause(rc, nodes)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "summarize count = count()"
	if got.Stage != want {
		t.Errorf("got %q, want %q (aggregate queries must never get shape columns)", got.Stage, want)
	}
}

func TestCompile_ReturnsShapeForSingleNode(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}},
	}}
	resolver := &fakeResolver{types: map[string]string{"vm": "Microsoft.Compute/virtualMachines"}}
	_, shape, err := Compile(context.Background(), ast, provider.Scope{}, resolver)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(shape.Nodes) != 1 || shape.Nodes[0].Variable != "v" || shape.Nodes[0].Kind != "Microsoft.Compute/virtualMachines" {
		t.Errorf("shape.Nodes = %+v, want one NodeShape{Variable: v, Kind: Microsoft.Compute/virtualMachines}", shape.Nodes)
	}
	if len(shape.Relationships) != 0 {
		t.Errorf("shape.Relationships = %+v, want empty", shape.Relationships)
	}
}

func TestCompile_ReturnsShapeForKindlessNode(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "x"}}}},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "x.name"}}},
	}}
	_, shape, err := Compile(context.Background(), ast, provider.Scope{}, &fakeResolver{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(shape.Nodes) != 1 || shape.Nodes[0].Variable != "x" || shape.Nodes[0].Kind != "" {
		t.Errorf("shape.Nodes = %+v, want one NodeShape{Variable: x, Kind: \"\"}", shape.Nodes)
	}
}

func TestCompile_ReturnsShapeForRelationship(t *testing.T) {
	vNode := &core.NodePattern{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}
	nNode := &core.NodePattern{ResourceProperties: &core.ResourceProperties{Name: "n", Kind: "nic"}}
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{
			Nodes: []*core.NodePattern{vNode, nNode},
			Relationships: []*core.Relationship{{
				ResourceProperties: &core.ResourceProperties{Name: "r", Kind: "CONTAINS"},
				Direction:          core.Right,
				LeftNode:           vNode,
				RightNode:          nNode,
			}},
		},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}, {JsonPath: "n.name"}}},
	}}
	resolver := &fakeResolver{types: map[string]string{
		"vm":  "Microsoft.Compute/virtualMachines",
		"nic": "Microsoft.Network/networkInterfaces",
	}}
	_, shape, err := Compile(context.Background(), ast, provider.Scope{}, resolver)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(shape.Nodes) != 2 {
		t.Fatalf("shape.Nodes = %+v, want 2 entries", shape.Nodes)
	}
	if shape.Nodes[0] != (NodeShape{Variable: "v", Kind: "Microsoft.Compute/virtualMachines"}) {
		t.Errorf("shape.Nodes[0] = %+v", shape.Nodes[0])
	}
	if shape.Nodes[1] != (NodeShape{Variable: "n", Kind: "Microsoft.Network/networkInterfaces"}) {
		t.Errorf("shape.Nodes[1] = %+v", shape.Nodes[1])
	}
	if len(shape.Relationships) != 1 || shape.Relationships[0] != (RelationshipShape{FromVariable: "v", ToVariable: "n", Kind: "CONTAINS"}) {
		t.Errorf("shape.Relationships = %+v, want one {v, n, CONTAINS}", shape.Relationships)
	}
}

func TestCompile_ReturnsEmptyShapeForAggregate(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v", Aggregate: "COUNT"}}},
	}}
	resolver := &fakeResolver{types: map[string]string{"vm": "Microsoft.Compute/virtualMachines"}}
	_, shape, err := Compile(context.Background(), ast, provider.Scope{}, resolver)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(shape.Nodes) != 0 {
		t.Errorf("shape.Nodes = %+v, want empty for an aggregate query", shape.Nodes)
	}
}
