package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/TrimTechBr/cyphercloud/pkg/core"
	"github.com/spf13/cobra"
	"golang.org/x/term"
	"gopkg.in/yaml.v3"
)

var (
	parseQuery      = core.ParseQuery
	newExecutorFunc = newExecutor
)

var queryCmd = &cobra.Command{
	Use:   "query [Cypher-inspired query]",
	Short: "Execute a Cypher-inspired query against Azure",
	Long:  `Use the 'query' subcommand to execute a single Cypher-inspired query against your Azure resources.`,
	Args:  cobra.ExactArgs(1),
	PreRunE: func(cmd *cobra.Command, args []string) error {
		// Set CleanOutput to true before validating format
		core.CleanOutput = true

		// Validate format flag
		f := cmd.Flag("format").Value.String()
		if f != "yaml" && f != "json" {
			return fmt.Errorf("invalid value for --format: must be 'json' or 'yaml'")
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		exec, err := newExecutorFunc(cmd)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error creating executor: ", err)
			os.Exit(1)
		}
		runQuery(cmd, exec, args, os.Stdout)
	},
}

func runQuery(cmd *cobra.Command, exec queryExecutor, args []string, w io.Writer) {
	queryStr := args[0]

	// Check if the input query consists only of comments and whitespace
	isOnlyComments := true
	potentialLines := strings.Split(queryStr, "\n")
	for _, potentialLine := range potentialLines {
		trimmedLine := strings.TrimSpace(potentialLine)
		if trimmedLine != "" && !strings.HasPrefix(trimmedLine, "//") {
			isOnlyComments = false
			break
		}
	}

	if isOnlyComments {
		// If only comments or empty, do nothing and exit cleanly.
		return
	}

	// Parse the query to get an AST
	ast, err := parseQuery(queryStr)
	if err != nil {
		fmt.Fprintln(w, "Error parsing query: ", err)
		return
	}

	// Execute the query
	results, err := exec.Execute(cmd.Context(), ast)
	if err != nil {
		fmt.Fprintln(w, "Error executing query: ", err)
		return
	}

	// Marshal data based on the output format
	var output []byte
	if core.OutputFormat == "json" {
		output, err = json.MarshalIndent(results.Data, "", "  ")
		if err == nil && !returnRawJsonOutput && term.IsTerminal(int(os.Stdout.Fd())) {
			output = []byte(formatJson(string(output)))
		}
	} else {
		output, err = yaml.Marshal(results.Data)
	}

	// Handle marshalling errors
	if err != nil {
		fmt.Fprintln(w, "Error marshalling results: ", err)
		return
	}

	if string(output) != "{}" {
		fmt.Fprintln(w, string(output))
	}
}

// queryExecutor is the minimal interface runQuery needs — satisfied by *executor.Executor.
// Declared here (rather than importing pkg/executor's concrete type directly into every call
// site) purely so tests can pass a lightweight stand-in without constructing a real provider.
type queryExecutor interface {
	Execute(ctx context.Context, ast *core.Expression) (core.QueryResult, error)
}

func init() {
	rootCmd.AddCommand(queryCmd)
	queryCmd.Flags().StringVar(&core.OutputFormat, "format", "json", "Output format (json or yaml)")
	queryCmd.PersistentFlags().BoolVarP(&returnRawJsonOutput, "raw-output", "r", false, "Disable JSON output formatting")
}
