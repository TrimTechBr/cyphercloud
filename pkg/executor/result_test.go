package executor

import (
	"testing"

	"github.com/TrimTechBr/cyphercloud/pkg/compiler/kql"
	"github.com/TrimTechBr/cyphercloud/pkg/provider"
)

func TestBuildQueryResult_SingleNodeNoEdges(t *testing.T) {
	shape := kql.QueryShape{Nodes: []kql.NodeShape{{Variable: "v", Kind: "Microsoft.Compute/virtualMachines"}}}
	rows := provider.QueryResult{Rows: []map[string]any{
		{"v_name": "web-01", "__shape_v_id": "id-1", "__shape_v_name": "web-01"},
		{"v_name": "web-02", "__shape_v_id": "id-2", "__shape_v_name": "web-02"},
	}}
	got := buildQueryResult(rows, shape)
	if len(got.Graph.Nodes) != 2 {
		t.Fatalf("Graph.Nodes = %+v, want 2", got.Graph.Nodes)
	}
	if len(got.Graph.Edges) != 0 {
		t.Errorf("Graph.Edges = %+v, want 0", got.Graph.Edges)
	}
	row0 := got.Data["row_0"].(map[string]any)
	if _, ok := row0["__shape_v_id"]; ok {
		t.Error("shape column leaked into Data")
	}
	if row0["v_name"] != "web-01" {
		t.Errorf("Data row 0 v_name = %v, want web-01", row0["v_name"])
	}
}

func TestBuildQueryResult_RelationshipDedupesNodesByID(t *testing.T) {
	shape := kql.QueryShape{
		Nodes: []kql.NodeShape{
			{Variable: "v", Kind: "Microsoft.Compute/virtualMachines"},
			{Variable: "n", Kind: "Microsoft.Network/networkInterfaces"},
		},
		Relationships: []kql.RelationshipShape{{FromVariable: "v", ToVariable: "n", Kind: "CONTAINS"}},
	}
	rows := provider.QueryResult{Rows: []map[string]any{
		{"__shape_v_id": "vm-1", "__shape_v_name": "web-01", "__shape_n_id": "nic-1", "__shape_n_name": "nic-a"},
		{"__shape_v_id": "vm-1", "__shape_v_name": "web-01", "__shape_n_id": "nic-2", "__shape_n_name": "nic-b"},
	}}
	got := buildQueryResult(rows, shape)
	if len(got.Graph.Nodes) != 3 {
		t.Fatalf("Graph.Nodes = %+v, want 3 (1 vm deduped + 2 distinct nics)", got.Graph.Nodes)
	}
	if len(got.Graph.Edges) != 2 {
		t.Fatalf("Graph.Edges = %+v, want 2 (one per row)", got.Graph.Edges)
	}
	for _, e := range got.Graph.Edges {
		if e.From != "vm-1" || e.Type != "CONTAINS" {
			t.Errorf("edge = %+v, want From=vm-1 Type=CONTAINS", e)
		}
	}
}

func TestBuildQueryResult_EmptyShapeProducesEmptyGraph(t *testing.T) {
	rows := provider.QueryResult{Rows: []map[string]any{{"count": 42}}}
	got := buildQueryResult(rows, kql.QueryShape{})
	if len(got.Graph.Nodes) != 0 || len(got.Graph.Edges) != 0 {
		t.Errorf("Graph = %+v, want empty for a shapeless (aggregate) result", got.Graph)
	}
	if got.Data["row_0"].(map[string]any)["count"] != 42 {
		t.Errorf("Data not preserved correctly: %+v", got.Data)
	}
}
