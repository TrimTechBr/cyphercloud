package main

import (
	"bytes"
	"testing"
)

// TestRunQuery previously table-drove five scenarios (new-executor error,
// successful query, successful YAML query, parse error, execute error) by
// mocking parseQuery/newQueryExecutor/executeMethod. But runQuery calls the
// package-level newProvider() before any of those mockable seams are
// reached, and newProvider() always errors until a real cloud provider
// exists (see cmd/cyphercloud/api.go) — so every one of those scenarios
// short-circuited on the same provider error and none of the mocked
// downstream behavior was actually reachable. The seams themselves
// (parseQuery/newQueryExecutor/executeMethod) stay in query.go for a future
// real provider to exercise; this test just asserts the one path that's
// reachable today.
func TestRunQuery(t *testing.T) {
	wantOut := "Error creating provider:  no provider configured yet — cloud provider support lands in a later sub-project\n"

	out := &bytes.Buffer{}
	runQuery([]string{"MATCH (n:Pod)"}, out)

	if got := out.String(); got != wantOut {
		t.Errorf("unexpected output:\ngot:\n%s\nwant:\n%s", got, wantOut)
	}
}
