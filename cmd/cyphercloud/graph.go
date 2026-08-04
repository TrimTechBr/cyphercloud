package main

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/TrimTechBr/cyphercloud/pkg/core"
)

func mergeGraphs(graph core.Graph, newGraph core.Graph) core.Graph {
	// merge the nodes
	graph.Nodes = append(graph.Nodes, newGraph.Nodes...)
	// merge the edges
	graph.Edges = append(graph.Edges, newGraph.Edges...)
	return graph
}

func drawGraph(graph core.Graph) (string, error) {
	ascii, err := dotToAscii(buildDotGraph(graph), true)
	if err != nil {
		return "", fmt.Errorf("error converting graph to ASCII: %w", err)
	}

	return "\n" + ascii, nil
}

// buildDotGraph renders graph as a Graphviz DOT string, labeling each node/edge with its
// Kind/Name (looked up from graph.Nodes by ID -- edge.From/To carry full resource IDs, not
// Kind/Name themselves, so the lookup matters).
func buildDotGraph(graph core.Graph) string {
	var graphString strings.Builder
	graphString.WriteString("graph {\n")
	if graphLayoutLR {
		graphString.WriteString("\trankdir = LR;\n\n")
	}

	nodesByID := make(map[string]core.Node, len(graph.Nodes))
	for _, node := range graph.Nodes {
		nodesByID[node.Id] = node
	}

	for _, edge := range graph.Edges {
		from := nodesByID[edge.From]
		to := nodesByID[edge.To]
		graphString.WriteString(fmt.Sprintf("\"*%s* %s\" -> \"*%s* %s\" [label=\":%s\"];\n",
			from.Kind, from.Name, to.Kind, to.Name, edge.Type))
	}

	// iterate over graph.Nodes and find nodes which are not in the graphString
	for _, node := range graph.Nodes {
		if !strings.Contains(graphString.String(), fmt.Sprintf("\"%s %s\"", node.Kind, node.Name)) {
			graphString.WriteString(fmt.Sprintf("\"*%s* %s\";\n", node.Kind, node.Name))
		}
	}

	graphString.WriteString("}")
	return graphString.String()
}

func dotToAscii(dot string, fancy bool) (string, error) {
	fmt.Println("Converting Graph to ASCII...")
	defer func() {
		fmt.Print("\033[1A\033[K") // Move cursor up one line and clear it
	}()

	url := "https://ascii.cyphernet.es/dot-to-ascii.php"
	boxart := 0
	if fancy {
		boxart = 1
	}

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", err
	}

	q := req.URL.Query()
	q.Add("boxart", strconv.Itoa(boxart))
	q.Add("src", dot)
	req.URL.RawQuery = q.Encode()

	response, err := http.Get(req.URL.String())
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return "", err
	}
	return string(body), nil
}
