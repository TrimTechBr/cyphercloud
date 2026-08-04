package main

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/TrimTechBr/cyphercloud/pkg/config"
	"github.com/TrimTechBr/cyphercloud/pkg/core"
	execpkg "github.com/TrimTechBr/cyphercloud/pkg/executor"
	"github.com/spf13/cobra"
)

// fakeQueryExecutor is a test-local stand-in satisfying the queryExecutor
// interface, following the same shape as pkg/executor's fakeProvider.
type fakeQueryExecutor struct {
	result core.QueryResult
	err    error
}

func (f *fakeQueryExecutor) Execute(ctx context.Context, ast *core.Expression) (core.QueryResult, error) {
	return f.result, f.err
}

func newTestQueryCmd() *cobra.Command {
	cmd := &cobra.Command{}
	cmd.SetContext(context.Background())
	return cmd
}

func TestRunQuery_ParseError(t *testing.T) {
	origParse := parseQuery
	defer func() { parseQuery = origParse }()
	parseQuery = func(query string) (*core.Expression, error) {
		return nil, errors.New("bad syntax")
	}

	out := &bytes.Buffer{}
	runQuery(newTestQueryCmd(), &fakeQueryExecutor{}, []string{"MATCH (n:Pod)"}, out)

	want := "Error parsing query:  bad syntax\n"
	if got := out.String(); got != want {
		t.Errorf("unexpected output:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestRunQuery_ExecuteError(t *testing.T) {
	origParse := parseQuery
	defer func() { parseQuery = origParse }()
	parseQuery = func(query string) (*core.Expression, error) {
		return &core.Expression{}, nil
	}

	out := &bytes.Buffer{}
	exec := &fakeQueryExecutor{err: errors.New("boom")}
	runQuery(newTestQueryCmd(), exec, []string{"MATCH (n:Pod)"}, out)

	want := "Error executing query:  boom\n"
	if got := out.String(); got != want {
		t.Errorf("unexpected output:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestRunQuery_SuccessJSON(t *testing.T) {
	origParse := parseQuery
	origFormat := core.OutputFormat
	defer func() { parseQuery = origParse; core.OutputFormat = origFormat }()
	parseQuery = func(query string) (*core.Expression, error) {
		return &core.Expression{}, nil
	}
	core.OutputFormat = "json"

	out := &bytes.Buffer{}
	exec := &fakeQueryExecutor{result: core.QueryResult{Data: map[string]interface{}{"name": "pod-1"}}}
	runQuery(newTestQueryCmd(), exec, []string{"MATCH (n:Pod)"}, out)

	want := "{\n  \"name\": \"pod-1\"\n}\n"
	if got := out.String(); got != want {
		t.Errorf("unexpected output:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestRunQuery_SuccessYAML(t *testing.T) {
	origParse := parseQuery
	origFormat := core.OutputFormat
	defer func() { parseQuery = origParse; core.OutputFormat = origFormat }()
	parseQuery = func(query string) (*core.Expression, error) {
		return &core.Expression{}, nil
	}
	core.OutputFormat = "yaml"

	out := &bytes.Buffer{}
	exec := &fakeQueryExecutor{result: core.QueryResult{Data: map[string]interface{}{"name": "pod-1"}}}
	runQuery(newTestQueryCmd(), exec, []string{"MATCH (n:Pod)"}, out)

	want := "name: pod-1\n\n"
	if got := out.String(); got != want {
		t.Errorf("unexpected output:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestRunQuery_OnlyComments(t *testing.T) {
	out := &bytes.Buffer{}
	// exec is never touched — a nil-result fake proves it: if runQuery called
	// Execute, the zero-value result would still produce "{}" and thus no
	// output, so instead we assert via a panic-on-call executor.
	exec := &panicOnCallExecutor{t: t}
	runQuery(newTestQueryCmd(), exec, []string{"// just a comment\n  \n"}, out)

	if got := out.String(); got != "" {
		t.Errorf("expected no output for comments-only query, got:\n%s", got)
	}
}

type panicOnCallExecutor struct{ t *testing.T }

func (p *panicOnCallExecutor) Execute(ctx context.Context, ast *core.Expression) (core.QueryResult, error) {
	p.t.Fatal("Execute should not be called for a comments-only query")
	return core.QueryResult{}, nil
}

// TestQueryCmdRun_ConstructsExecutorExactlyOnce drives queryCmd.Run itself (not
// newExecutorFunc directly) and counts how many times construction happens as a
// result. This is the actual regression check for the double-construction bug:
// the old code built a provider/executor once in Run (discarded) and again
// inside runQuery. newExecutorFunc must succeed here (Run os.Exit(1)s on error,
// which would kill the test process), so it returns a real *executor.Executor
// wrapping a nil provider -- safe because parseQuery is forced to fail first,
// so runQuery returns before ever reaching exec.Execute (the only place the
// provider would be touched). If a second newExecutorFunc/runQuery-internal
// construction call were reintroduced, calls would be 2 and this test would fail.
func TestQueryCmdRun_ConstructsExecutorExactlyOnce(t *testing.T) {
	origNewExecutorFunc := newExecutorFunc
	origParseQuery := parseQuery
	defer func() {
		newExecutorFunc = origNewExecutorFunc
		parseQuery = origParseQuery
	}()

	calls := 0
	newExecutorFunc = func(cmd *cobra.Command) (*execpkg.Executor, error) {
		calls++
		return execpkg.New(nil, config.ProfileConfig{}), nil
	}
	parseQuery = func(q string) (*core.Expression, error) {
		return nil, errors.New("stop here, we only care about construction count")
	}

	queryCmd.Run(queryCmd, []string{"MATCH (v) RETURN v"})

	if calls != 1 {
		t.Errorf("newExecutorFunc called %d times via queryCmd.Run, want exactly 1", calls)
	}
}
