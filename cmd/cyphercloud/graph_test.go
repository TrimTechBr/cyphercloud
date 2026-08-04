package main

import (
	"reflect"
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

// Note: We're not testing dotToAscii function as it depends on an external service
