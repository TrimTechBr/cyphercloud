package kql

import (
	"testing"

	"github.com/TrimTechBr/cyphercloud/pkg/core"
)

func intPtr(i int) *int { return &i }

func TestCompileReturnClause_PlainProjectionDefaultAlias(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}}
	got, err := compileReturnClause(rc, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "project v_name = v.name"
	if got.Stage != want {
		t.Errorf("got %q, want %q", got.Stage, want)
	}
	if got.Skip != nil || got.Limit != nil {
		t.Errorf("expected Skip and Limit to be nil, got Skip=%v Limit=%v", got.Skip, got.Limit)
	}
}

func TestCompileReturnClause_PlainProjectionWithAlias(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name", Alias: "vmName"}}}
	got, err := compileReturnClause(rc, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "project vmName = v.name"
	if got.Stage != want {
		t.Errorf("got %q, want %q", got.Stage, want)
	}
}

func TestCompileReturnClause_MultipleItems(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{
		{JsonPath: "v.name"},
		{JsonPath: "n.name"},
	}}
	got, err := compileReturnClause(rc, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "project v_name = v.name, n_name = n.name"
	if got.Stage != want {
		t.Errorf("got %q, want %q", got.Stage, want)
	}
}

func TestCompileReturnClause_Count(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v", Aggregate: "COUNT"}}}
	got, err := compileReturnClause(rc, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "summarize count = count()"
	if got.Stage != want {
		t.Errorf("got %q, want %q", got.Stage, want)
	}
}

func TestCompileReturnClause_CountWithAlias(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v", Aggregate: "COUNT", Alias: "total"}}}
	got, err := compileReturnClause(rc, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "summarize total = count()"
	if got.Stage != want {
		t.Errorf("got %q, want %q", got.Stage, want)
	}
}

func TestCompileReturnClause_Sum(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "d.sizeGB", Aggregate: "SUM", Alias: "totalGB"}}}
	got, err := compileReturnClause(rc, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "summarize totalGB = sum(todouble(d.sizeGB))"
	if got.Stage != want {
		t.Errorf("got %q, want %q", got.Stage, want)
	}
}

func TestCompileReturnClause_OrderBy(t *testing.T) {
	rc := &core.ReturnClause{
		Items:   []*core.ReturnItem{{JsonPath: "v.name"}},
		OrderBy: []*core.OrderByItem{{Field: "v.name", Direction: "DESC"}},
	}
	got, err := compileReturnClause(rc, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "project v_name = v.name | order by tostring(v_name) desc"
	if got.Stage != want {
		t.Errorf("got %q, want %q", got.Stage, want)
	}
}

func TestCompileReturnClause_OrderByExplicitAlias(t *testing.T) {
	rc := &core.ReturnClause{
		Items:   []*core.ReturnItem{{JsonPath: "v.name", Alias: "n"}},
		OrderBy: []*core.OrderByItem{{Field: "n", Direction: "ASC"}},
	}
	got, err := compileReturnClause(rc, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "project n = v.name | order by tostring(n) asc"
	if got.Stage != want {
		t.Errorf("got %q, want %q", got.Stage, want)
	}
}

func TestCompileReturnClause_OrderByUnknownFieldIsError(t *testing.T) {
	rc := &core.ReturnClause{
		Items:   []*core.ReturnItem{{JsonPath: "v.name"}},
		OrderBy: []*core.OrderByItem{{Field: "v.somethingElse", Direction: "ASC"}},
	}
	_, err := compileReturnClause(rc, nil)
	if err == nil {
		t.Fatal("expected error for an ORDER BY field not matching any RETURN item, got nil")
	}
}

func TestCompileReturnClause_Limit(t *testing.T) {
	rc := &core.ReturnClause{
		Items: []*core.ReturnItem{{JsonPath: "v.name"}},
		Limit: intPtr(10),
	}
	got, err := compileReturnClause(rc, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "project v_name = v.name | take 10"
	if got.Stage != want {
		t.Errorf("got %q, want %q", got.Stage, want)
	}
	if got.Skip != nil || got.Limit != nil {
		t.Errorf("Limit-only should not populate Skip/Limit fields (it uses KQL take instead): got Skip=%v Limit=%v", got.Skip, got.Limit)
	}
}

func TestCompileReturnClause_SkipAndLimit(t *testing.T) {
	rc := &core.ReturnClause{
		Items: []*core.ReturnItem{{JsonPath: "v.name"}},
		Skip:  intPtr(20),
		Limit: intPtr(10),
	}
	got, err := compileReturnClause(rc, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "project v_name = v.name"
	if got.Stage != want {
		t.Errorf("Stage got %q, want %q (SKIP must never appear in KQL text)", got.Stage, want)
	}
	if got.Skip == nil || *got.Skip != 20 {
		t.Errorf("Skip = %v, want 20", got.Skip)
	}
	if got.Limit == nil || *got.Limit != 10 {
		t.Errorf("Limit = %v, want 10 (must travel with Skip once Skip is set)", got.Limit)
	}
}

func TestCompileReturnClause_SkipOnly(t *testing.T) {
	rc := &core.ReturnClause{
		Items: []*core.ReturnItem{{JsonPath: "v.name"}},
		Skip:  intPtr(5),
	}
	got, err := compileReturnClause(rc, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Skip == nil || *got.Skip != 5 {
		t.Errorf("Skip = %v, want 5", got.Skip)
	}
	if got.Limit != nil {
		t.Errorf("Limit should stay nil when the AST has no Limit, got %v", got.Limit)
	}
}

func TestCompileReturnClause_MixedPlainAndAggregateIsError(t *testing.T) {
	rc := &core.ReturnClause{Items: []*core.ReturnItem{
		{JsonPath: "v", Aggregate: "COUNT"},
		{JsonPath: "v.name"},
	}}
	_, err := compileReturnClause(rc, nil)
	if err == nil {
		t.Fatal("expected error for mixed plain and aggregate items, got nil")
	}
}
