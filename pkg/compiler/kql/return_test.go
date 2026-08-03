package kql

import (
	"testing"

	"github.com/TrimTechBr/cyphercloud/pkg/core"
)

func intPtr(i int) *int { return &i }

func TestCompileReturnClause_PlainProjectionDefaultAlias(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}}
	got, err := compileReturnClause(rc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "project v_name = v.name"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileReturnClause_PlainProjectionWithAlias(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name", Alias: "vmName"}}}
	got, err := compileReturnClause(rc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "project vmName = v.name"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileReturnClause_MultipleItems(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{
		{JsonPath: "v.name"},
		{JsonPath: "n.name"},
	}}
	got, err := compileReturnClause(rc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "project v_name = v.name, n_name = n.name"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileReturnClause_Count(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v", Aggregate: "COUNT"}}}
	got, err := compileReturnClause(rc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "summarize count = count()"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileReturnClause_CountWithAlias(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v", Aggregate: "COUNT", Alias: "total"}}}
	got, err := compileReturnClause(rc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "summarize total = count()"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileReturnClause_Sum(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "d.sizeGB", Aggregate: "SUM", Alias: "totalGB"}}}
	got, err := compileReturnClause(rc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "summarize totalGB = sum(d.sizeGB)"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileReturnClause_OrderBy(t *testing.T) {
	rc := &core.ReturnClause{
		Items:   []*core.ReturnItem{{JsonPath: "v.name"}},
		OrderBy: []*core.OrderByItem{{Field: "v.name", Direction: "DESC"}},
	}
	got, err := compileReturnClause(rc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "project v_name = v.name | order by v.name desc"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileReturnClause_Limit(t *testing.T) {
	rc := &core.ReturnClause{
		Items: []*core.ReturnItem{{JsonPath: "v.name"}},
		Limit: intPtr(10),
	}
	got, err := compileReturnClause(rc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "project v_name = v.name | take 10"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileReturnClause_SkipAndLimit(t *testing.T) {
	rc := &core.ReturnClause{
		Items: []*core.ReturnItem{{JsonPath: "v.name"}},
		Skip:  intPtr(20),
		Limit: intPtr(10),
	}
	got, err := compileReturnClause(rc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "project v_name = v.name | serialize | extend __rn = row_number() | where __rn > 20 | take 10"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileReturnClause_MixedPlainAndAggregateIsError(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{
		{JsonPath: "v", Aggregate: "COUNT"},
		{JsonPath: "v.name"},
	}}
	_, err := compileReturnClause(rc)
	if err == nil {
		t.Fatal("expected error for mixed plain and aggregate items, got nil")
	}
}
