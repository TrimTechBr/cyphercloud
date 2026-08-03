package main

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/TrimTechBr/cyphercloud/pkg/config"
	"github.com/TrimTechBr/cyphercloud/pkg/core"
	"github.com/TrimTechBr/cyphercloud/pkg/executor"
	"github.com/TrimTechBr/cyphercloud/pkg/provider"
	"github.com/TrimTechBr/cyphercloud/pkg/provider/azure"
	"github.com/gin-gonic/gin"
	"github.com/spf13/cobra"
)

type QueryRequest struct {
	Query string `json:"query"`
}

type QueryResponse struct {
	Result string `json:"result"`
	Graph  string `json:"graph"`
}

// newExecutor resolves the --cloud/--profile selection (flags on cmd, env vars, then config
// files), constructs the corresponding provider, and wraps both in an *executor.Executor.
func newExecutor(cmd *cobra.Command) (*executor.Executor, error) {
	cloudFlag, _ := cmd.Flags().GetString("cloud")
	profileFlag, _ := cmd.Flags().GetString("profile")

	localPath := ".cyphercloud/config"
	globalPath, err := config.GlobalConfigPath()
	if err != nil {
		return nil, fmt.Errorf("resolving global config path: %w", err)
	}

	sel, err := config.Resolve(config.ResolveOptions{
		CloudFlag: cloudFlag, ProfileFlag: profileFlag,
		LocalPath: localPath, GlobalPath: globalPath,
	})
	if err != nil {
		return nil, err
	}
	profileConfig, err := config.ResolveProfileConfig(sel, localPath, globalPath)
	if err != nil {
		return nil, err
	}

	var p provider.Provider
	switch sel.Cloud {
	case "azure":
		p, err = azure.New()
	default:
		return nil, fmt.Errorf("unsupported cloud %q — only \"azure\" is supported today", sel.Cloud)
	}
	if err != nil {
		return nil, fmt.Errorf("constructing %s provider: %w", sel.Cloud, err)
	}

	return executor.New(p, profileConfig), nil
}

func setupAPIRoutes(router *gin.Engine) {
	api := router.Group("/api")
	{
		api.POST("/query", handleQuery)
		api.GET("/health", handleHealth)

		api.GET("/config", handleGetConfig)
		api.POST("/config", handleSetConfig)
	}
}

func handleQuery(c *gin.Context) {
	var req QueryRequest
	if err := c.BindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Invalid request: %v", err)})
		return
	}

	// Create the provider
	p, err := newProvider()
	if err != nil {
		fmt.Printf("Provider error: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Error creating provider: %v", err)})
		return
	}

	// Initialize the executor instance with the provider
	executor := core.GetQueryExecutorInstance(p)
	if executor == nil {
		fmt.Printf("Failed to initialize executor\n")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to initialize query executor"})
		return
	}

	// Parse the query
	ast, err := core.ParseQuery(req.Query)
	if err != nil {
		fmt.Printf("Parse error: %v\n", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Error parsing query: %v", err)})
		return
	}

	// Execute the query
	result, err := executor.Execute(ast, core.Namespace)
	if err != nil {
		fmt.Printf("Execution error: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Error executing query: %v", err)})
		return
	}

	// Deduplicate nodes before serialization
	seenNodes := make(map[string]bool)
	var dedupedNodes []core.Node
	for _, node := range result.Graph.Nodes {
		nodeKey := fmt.Sprintf("%s/%s", node.Kind, node.Name)
		if !seenNodes[nodeKey] {
			seenNodes[nodeKey] = true
			dedupedNodes = append(dedupedNodes, node)
		}
	}
	result.Graph.Nodes = dedupedNodes

	// Convert to JSON
	resultJson, err := json.Marshal(result.Data)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Error marshaling result: %v", err)})
		return
	}

	// Sanitize the graph before marshalling
	cleanGraph, err := sanitizeGraph(result.Graph, string(resultJson))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Error sanitizing graph: %v", err)})
		return
	}
	result.Graph = cleanGraph

	graphJson, err := json.Marshal(result.Graph)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Error marshaling graph: %v", err)})
		return
	}

	c.JSON(http.StatusOK, QueryResponse{
		Result: string(resultJson),
		Graph:  string(graphJson),
	})
}

func handleHealth(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func handleSetConfig(c *gin.Context) {
	var config struct {
		DryRun *bool `json:"dryRun"`
	}

	if err := c.BindJSON(&config); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Invalid request: %v", err)})
		return
	}

	// Update dry run mode if provided. We only store the flag here; nothing
	// currently reads it back (dry-run application was removed with the
	// Kubernetes-specific execution engine).
	if config.DryRun != nil {
		DryRun = *config.DryRun
	}

	// Return the updated configuration
	c.JSON(http.StatusOK, gin.H{
		"dryRun": DryRun,
	})
}

func handleGetConfig(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"dryRun": DryRun,
	})
}
