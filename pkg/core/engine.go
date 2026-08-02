// pkg/core/engine.go
package core

import (
	"fmt"
	"sync"

	"github.com/avitaltamir/cyphernetes/pkg/provider"
)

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

type QueryExecutor struct {
	provider provider.Provider
}

var (
	executorInstance *QueryExecutor
	once             sync.Once
	Namespace        string
	// KubeContext is the kubeconfig context to use. When empty, the kubeconfig's
	// current-context is used. Set via the global --context CLI flag.
	//
	// This is vestigial: it has no effect until CLI wiring (a later sub-project)
	// replaces it with cloud-native scope selection.
	KubeContext   string
	LogLevel      string
	OutputFormat  string
	AllNamespaces bool
	CleanOutput   bool
	NoColor       bool
)

func NewQueryExecutor(p provider.Provider) (*QueryExecutor, error) {
	if p == nil {
		return nil, fmt.Errorf("provider cannot be nil")
	}

	return &QueryExecutor{
		provider: p,
	}, nil
}

// Execute is a stub. The real query execution engine (compiling the AST to a
// cloud-native query and calling the provider's NativeGraphQuerier) lands in a
// later sub-project.
func (q *QueryExecutor) Execute(ast *Expression, namespace string) (QueryResult, error) {
	return QueryResult{}, fmt.Errorf("query execution not yet implemented — the Azure provider and query compiler land in a later sub-project")
}

func GetQueryExecutorInstance(p provider.Provider) *QueryExecutor {
	once.Do(func() {
		if p == nil {
			fmt.Println("Error creating query executor: executor error")
			return
		}

		executor, err := NewQueryExecutor(p)
		if err != nil {
			fmt.Printf("Error creating QueryExecutor instance: %v\n", err)
			return
		}

		executorInstance = executor
	})
	return executorInstance
}

func (q *QueryExecutor) Provider() provider.Provider {
	return q.provider
}
