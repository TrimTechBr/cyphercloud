package executor

import (
	"fmt"
	"slices"
	"strings"

	"github.com/TrimTechBr/cyphercloud/pkg/compiler/kql"
	"github.com/TrimTechBr/cyphercloud/pkg/core"
	"github.com/TrimTechBr/cyphercloud/pkg/provider"
)

// buildQueryResult converts a provider.QueryResult's flat rows into a core.QueryResult, using
// shape to strip the hidden __shape_ columns out of Data and reconstruct Graph from them. Nodes
// are deduplicated by ID across rows (the same node can repeat once per row it appears in, e.g.
// a VM with multiple NICs); edges are not deduplicated -- each row's join contributes one edge,
// reflecting the query's own row multiplicity.
func buildQueryResult(result provider.QueryResult, shape kql.QueryShape) core.QueryResult {
	data := make(map[string]interface{}, len(result.Rows))
	nodesByID := make(map[string]core.Node)
	var edges []core.Edge

	for i, row := range result.Rows {
		clean := make(map[string]any, len(row))
		for k, v := range row {
			if strings.HasPrefix(k, "__shape_") {
				continue
			}
			clean[k] = v
		}
		data[fmt.Sprintf("row_%d", i)] = clean

		for _, n := range shape.Nodes {
			id, _ := row[fmt.Sprintf("__shape_%s_id", n.Variable)].(string)
			if id == "" {
				continue
			}
			name, _ := row[fmt.Sprintf("__shape_%s_name", n.Variable)].(string)
			nodesByID[id] = core.Node{Id: id, Kind: n.Kind, Name: name}
		}
		for _, r := range shape.Relationships {
			fromID, _ := row[fmt.Sprintf("__shape_%s_id", r.FromVariable)].(string)
			toID, _ := row[fmt.Sprintf("__shape_%s_id", r.ToVariable)].(string)
			if fromID == "" || toID == "" {
				continue
			}
			edges = append(edges, core.Edge{From: fromID, To: toID, Type: r.Kind})
		}
	}

	nodes := make([]core.Node, 0, len(nodesByID))
	for _, n := range nodesByID {
		nodes = append(nodes, n)
	}
	slices.SortFunc(nodes, func(a, b core.Node) int { return strings.Compare(a.Id, b.Id) })
	return core.QueryResult{Data: data, Graph: core.Graph{Nodes: nodes, Edges: edges}}
}
