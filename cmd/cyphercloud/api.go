package main

import (
	"context"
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

func setupAPIRoutes(router *gin.Engine, exec queryExecutor) {
	api := router.Group("/api")
	{
		api.POST("/query", handleQuery(exec))
		api.GET("/health", handleHealth)

		api.GET("/config", handleGetConfig)
		api.POST("/config", handleSetConfig)

		if fetcher, ok := exec.(resourcePropertiesFetcher); ok {
			api.GET("/resource", handleResource(fetcher))
		}
	}
}

// resourcePropertiesFetcher is the minimal interface handleResource needs -- declared
// separately from queryExecutor (query.go) since query.go/shell.go's Run/RunE don't need
// this capability and shouldn't have to satisfy it.
type resourcePropertiesFetcher interface {
	GetResourceProperties(ctx context.Context, kind, id string) (json.RawMessage, error)
}

func handleResource(fetcher resourcePropertiesFetcher) gin.HandlerFunc {
	return func(c *gin.Context) {
		kind := c.Query("kind")
		id := c.Query("id")
		if kind == "" || id == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "both kind and id query parameters are required"})
			return
		}

		props, err := fetcher.GetResourceProperties(c.Request.Context(), kind, id)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Error fetching resource: %v", err)})
			return
		}

		c.Data(http.StatusOK, "application/json", props)
	}
}

func handleQuery(exec queryExecutor) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req QueryRequest
		if err := c.BindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Invalid request: %v", err)})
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
		result, err := exec.Execute(c.Request.Context(), ast)
		if err != nil {
			fmt.Printf("Execution error: %v\n", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Error executing query: %v", err)})
			return
		}

		// Convert to JSON
		resultJson, err := json.Marshal(result.Data)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Error marshaling result: %v", err)})
			return
		}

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
