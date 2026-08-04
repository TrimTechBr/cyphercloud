// pkg/core/engine.go
package core

type Node struct {
	Id        string
	Kind      string
	Name      string
	Namespace string
}

type Edge struct {
	From string
	To   string
	Type string
}

type Graph struct {
	Nodes []Node
	Edges []Edge
}

type QueryResult struct {
	Data  map[string]interface{}
	Graph Graph
}

var (
	LogLevel     string
	OutputFormat string
	CleanOutput  bool
	NoColor      bool
)
