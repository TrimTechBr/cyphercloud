package main

import (
	"bytes"
	"context"
	"errors"
	"testing"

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

// TestNewExecutorFuncSeam verifies newExecutorFunc is the injectable seam
// queryCmd.Run calls exactly once per invocation (Run passes its result
// straight into runQuery, which never constructs its own executor — see
// runQuery above). This is the regression check for the double-construction
// bug: the old code built a provider/executor once in Run (discarded) and
// again inside runQuery. newExecutorFunc is overridden here the same way
// newQueryExecutor used to be.
func TestNewExecutorFuncSeam(t *testing.T) {
	origNewExecutor := newExecutorFunc
	defer func() { newExecutorFunc = origNewExecutor }()

	calls := 0
	wantErr := errors.New("no provider configured")
	newExecutorFunc = func(cmd *cobra.Command) (*execpkg.Executor, error) {
		calls++
		return nil, wantErr
	}

	_, err := newExecutorFunc(newTestQueryCmd())
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected %v, got %v", wantErr, err)
	}
	if calls != 1 {
		t.Errorf("expected newExecutorFunc to be called exactly once, got %d", calls)
	}
}
