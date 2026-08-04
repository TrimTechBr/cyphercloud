package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/TrimTechBr/cyphercloud/pkg/core"
)

func TestMergeGraphs(t *testing.T) {
	graph1 := core.Graph{
		Nodes: []core.Node{{Id: "Pod/pod1", Kind: "Pod", Name: "pod1"}},
		Edges: []core.Edge{{From: "Pod/pod1", To: "Service/svc1", Type: "EXPOSE"}},
	}
	graph2 := core.Graph{
		Nodes: []core.Node{{Id: "Service/svc1", Kind: "Service", Name: "svc1"}},
		Edges: []core.Edge{{From: "Service/svc1", To: "Ingress/ing1", Type: "ROUTE"}},
	}
	expected := core.Graph{
		Nodes: []core.Node{
			{Id: "Pod/pod1", Kind: "Pod", Name: "pod1"},
			{Id: "Service/svc1", Kind: "Service", Name: "svc1"},
		},
		Edges: []core.Edge{
			{From: "Pod/pod1", To: "Service/svc1", Type: "EXPOSE"},
			{From: "Service/svc1", To: "Ingress/ing1", Type: "ROUTE"},
		},
	}

	result := mergeGraphs(graph1, graph2)
	if !reflect.DeepEqual(result, expected) {
		t.Errorf("Expected %+v, but got %+v", expected, result)
	}
}

func TestDrawGraph(t *testing.T) {
	graph := core.Graph{
		Nodes: []core.Node{
			{Id: "Pod/pod1", Kind: "Pod", Name: "pod1"},
			{Id: "Service/svc1", Kind: "Service", Name: "svc1"},
		},
		Edges: []core.Edge{
			{From: "Pod/pod1", To: "Service/svc1", Type: "EXPOSES"},
		},
	}

	_, err := drawGraph(graph)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	// Note: We're not checking the actual ASCII output here as it depends on an external service
}

func TestBuildDotGraph_EdgeLabelsUseNodeKindAndNameLookedUpByID(t *testing.T) {
	// Node IDs shaped like real Azure resource IDs (F1b regression): the old code parsed
	// edge.From/To by splitting on "/" and taking parts[0]/parts[1], which for a real resource
	// ID (leading "/") yielded kind="" name="subscriptions" instead of the real Kind/Name.
	vmID := "/subscriptions/11111111-1111-1111-1111-111111111111/resourceGroups/rg-etl/providers/Microsoft.Compute/virtualMachines/vm1"
	nicID := "/subscriptions/11111111-1111-1111-1111-111111111111/resourceGroups/rg-etl/providers/Microsoft.Network/networkInterfaces/vm1-nic"

	graph := core.Graph{
		Nodes: []core.Node{
			{Id: vmID, Kind: "Microsoft.Compute/virtualMachines", Name: "vm1"},
			{Id: nicID, Kind: "Microsoft.Network/networkInterfaces", Name: "vm1-nic"},
		},
		Edges: []core.Edge{
			{From: vmID, To: nicID, Type: "CONTAINS"},
		},
	}

	dot := buildDotGraph(graph)

	wantEdge := `"*Microsoft.Compute/virtualMachines* vm1" -> "*Microsoft.Network/networkInterfaces* vm1-nic" [label=":CONTAINS"];`
	if !strings.Contains(dot, wantEdge) {
		t.Errorf("buildDotGraph output missing correct edge line.\nwant substring: %s\ngot:\n%s", wantEdge, dot)
	}

	// The bug this guards against: parsing the ID string instead of looking up Kind/Name
	// produced kind="" name="subscriptions" for every edge endpoint -- rendered as "** subscriptions"
	// (one literal "*" from the "*%s*" format, one from the empty Kind substituted into it).
	if strings.Contains(dot, `"** subscriptions"`) {
		t.Errorf("buildDotGraph output contains the pre-fix garbage label (kind=\"\" name=\"subscriptions\"):\n%s", dot)
	}
}

// Note: We're not testing dotToAscii function as it depends on an external service
