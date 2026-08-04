package kql

import (
	"context"
	"testing"

	"github.com/TrimTechBr/cyphercloud/pkg/core"
	"github.com/TrimTechBr/cyphercloud/pkg/provider"
)

func TestCompile_SingleNodeWithWhereAndReturn(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{
			Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}},
			ExtraFilters: []*core.Filter{
				{Type: "KeyValuePair", KeyValuePair: &core.KeyValuePair{Key: "v.location", Value: "eastus", Operator: "EQUALS"}},
			},
		},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}},
	}}
	scope := provider.Scope{Contexts: []string{"sub-1"}}
	resolver := &fakeResolver{types: map[string]string{"vm": "Microsoft.Compute/virtualMachines"}}

	got, _, err := Compile(context.Background(), ast, scope, resolver)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Resources | where type =~ 'Microsoft.Compute/virtualMachines' | project v = pack_all() | where v.location == 'eastus' | project v_name = v.name, __shape_v_id = v.id, __shape_v_name = v.name"
	if got.Raw != want {
		t.Errorf("Raw got  %q\nRaw want %q", got.Raw, want)
	}
	if got.Scope.Contexts[0] != "sub-1" {
		t.Errorf("Scope not passed through: got %+v", got.Scope)
	}
}

func TestCompile_KindlessNode(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "x"}, IsAnonymous: false}}},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "x.name"}}},
	}}
	got, _, err := Compile(context.Background(), ast, provider.Scope{}, &fakeResolver{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Resources | project x = pack_all() | project x_name = x.name, __shape_x_id = x.id, __shape_x_name = x.name"
	if got.Raw != want {
		t.Errorf("got %q, want %q", got.Raw, want)
	}
}

func TestCompile_RelationshipPattern(t *testing.T) {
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
	got, _, err := Compile(context.Background(), ast, provider.Scope{}, resolver)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Resources | where type =~ 'Microsoft.Compute/virtualMachines' | project v = pack_all() | mv-expand ref = v.properties.networkProfile.networkInterfaces | extend __fromKey = tostring(ref.id) | join kind=inner (Resources | where type =~ 'Microsoft.Network/networkInterfaces' | project n = pack_all() | extend __toKey = tostring(n.id)) on $left.__fromKey == $right.__toKey | project-away __fromKey, __toKey, ref | project v_name = v.name, n_name = n.name, __shape_v_id = v.id, __shape_v_name = v.name, __shape_n_id = n.id, __shape_n_name = n.name"
	if got.Raw != want {
		t.Errorf("Raw got  %q\nRaw want %q", got.Raw, want)
	}
}

func TestCompile_InlineNodeProperty(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{
			Name: "v", Kind: "vm",
			Properties: &core.Properties{PropertyList: []*core.Property{{Key: "name", Value: "web-01"}}},
		}}}},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}},
	}}
	resolver := &fakeResolver{types: map[string]string{"vm": "Microsoft.Compute/virtualMachines"}}
	got, _, err := Compile(context.Background(), ast, provider.Scope{}, resolver)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Resources | where type =~ 'Microsoft.Compute/virtualMachines' | project v = pack_all() | where v.name == 'web-01' | project v_name = v.name, __shape_v_id = v.id, __shape_v_name = v.name"
	if got.Raw != want {
		t.Errorf("got %q, want %q", got.Raw, want)
	}
}

// TestCompile_TagBracketStringKey covers a WHERE filter and a RETURN item on a bracket
// string-keyed tag path (v.tags["Centro de Custo"]) end to end: the WHERE predicate must
// embed the bracket syntax verbatim (valid Kusto dynamic-object indexing), and the RETURN
// item -- since it has no explicit alias -- must get a sanitized column name with no raw
// quotes or spaces, which are not legal in a bare Kusto identifier.
func TestCompile_TagBracketStringKey(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{
			Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}},
			ExtraFilters: []*core.Filter{
				{Type: "KeyValuePair", KeyValuePair: &core.KeyValuePair{Key: `v.tags["Centro de Custo"]`, Value: "20010", Operator: "EQUALS"}},
			},
		},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: `v.tags["Centro de Custo"]`}}},
	}}
	resolver := &fakeResolver{types: map[string]string{"vm": "Microsoft.Compute/virtualMachines"}}

	got, _, err := Compile(context.Background(), ast, provider.Scope{}, resolver)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := `Resources | where type =~ 'Microsoft.Compute/virtualMachines' | project v = pack_all() | where v.tags["Centro de Custo"] == '20010' | project v_tags__Centro_de_Custo__ = v.tags["Centro de Custo"], __shape_v_id = v.id, __shape_v_name = v.name`
	if got.Raw != want {
		t.Errorf("got  %q\nwant %q", got.Raw, want)
	}
}

func TestCompile_RejectsCreateClause(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{&core.CreateClause{}}}
	_, _, err := Compile(context.Background(), ast, provider.Scope{}, &fakeResolver{})
	if err == nil {
		t.Fatal("expected error for CREATE, got nil")
	}
}

func TestCompile_RejectsSetClause(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
		&core.SetClause{},
	}}
	_, _, err := Compile(context.Background(), ast, provider.Scope{}, &fakeResolver{})
	if err == nil {
		t.Fatal("expected error for SET, got nil")
	}
}

func TestCompile_RejectsDeleteClause(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
		&core.DeleteClause{NodeIds: []string{"v"}},
	}}
	_, _, err := Compile(context.Background(), ast, provider.Scope{}, &fakeResolver{})
	if err == nil {
		t.Fatal("expected error for DELETE, got nil")
	}
}

func TestCompile_RejectsMissingReturnClause(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
	}}
	_, _, err := Compile(context.Background(), ast, provider.Scope{}, &fakeResolver{})
	if err == nil {
		t.Fatal("expected error for a MATCH with no RETURN, got nil")
	}
}

func TestCompile_RejectsTooManyNodesWithNoRelationship(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{
			{ResourceProperties: &core.ResourceProperties{Name: "a", Kind: "vm"}},
			{ResourceProperties: &core.ResourceProperties{Name: "b", Kind: "disk"}},
		}},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "a.name"}}},
	}}
	_, _, err := Compile(context.Background(), ast, provider.Scope{}, &fakeResolver{})
	if err == nil {
		t.Fatal("expected error for two unrelated nodes, got nil")
	}
}

func TestCompile_RejectsSubMatchFilter(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{
			Nodes:        []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}},
			ExtraFilters: []*core.Filter{{Type: "SubMatch", SubMatch: &core.SubMatch{ReferenceNodeName: "v"}}},
		},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}},
	}}
	resolver := &fakeResolver{types: map[string]string{"vm": "Microsoft.Compute/virtualMachines"}}
	_, _, err := Compile(context.Background(), ast, provider.Scope{}, resolver)
	if err == nil {
		t.Fatal("expected error for a SubMatch filter, got nil")
	}
}

func TestCompile_SkipProducesNoKQLTextButSetsCompiledQueryFields(t *testing.T) {
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
		&core.ReturnClause{
			Items: []*core.ReturnItem{{JsonPath: "v.name"}},
			Skip:  intPtr(20),
			Limit: intPtr(10),
		},
	}}
	resolver := &fakeResolver{types: map[string]string{"vm": "Microsoft.Compute/virtualMachines"}}
	got, _, err := Compile(context.Background(), ast, provider.Scope{}, resolver)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Resources | where type =~ 'Microsoft.Compute/virtualMachines' | project v = pack_all() | project v_name = v.name, __shape_v_id = v.id, __shape_v_name = v.name"
	if got.Raw != want {
		t.Errorf("Raw got  %q\nRaw want %q (must not contain take/serialize/row_number)", got.Raw, want)
	}
	if got.Skip == nil || *got.Skip != 20 {
		t.Errorf("Skip = %v, want 20", got.Skip)
	}
	if got.Limit == nil || *got.Limit != 10 {
		t.Errorf("Limit = %v, want 10", got.Limit)
	}
}

func TestCompile_UnknownRelationshipPairPropagatesError(t *testing.T) {
	aNode := &core.NodePattern{ResourceProperties: &core.ResourceProperties{Name: "a", Kind: "vm"}}
	bNode := &core.NodePattern{ResourceProperties: &core.ResourceProperties{Name: "b", Kind: "aks"}}
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{
			Nodes:         []*core.NodePattern{aNode, bNode},
			Relationships: []*core.Relationship{{Direction: core.Right, LeftNode: aNode, RightNode: bNode}},
		},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "a.name"}}},
	}}
	resolver := &fakeResolver{types: map[string]string{
		"vm":  "Microsoft.Compute/virtualMachines",
		"aks": "Microsoft.ContainerService/managedClusters",
	}}
	_, _, err := Compile(context.Background(), ast, provider.Scope{}, resolver)
	if err == nil {
		t.Fatal("expected error for an unmapped relationship pair, got nil")
	}
}
