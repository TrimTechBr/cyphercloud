package kql

import (
	"testing"

	"github.com/TrimTechBr/cyphercloud/pkg/core"
)

func TestCompileKeyValuePair_Operators(t *testing.T) {
	cases := []struct {
		operator string
		want     string
	}{
		{"EQUALS", "v.location == 'eastus'"},
		{"NOT_EQUALS", "v.location != 'eastus'"},
		{"GREATER_THAN", "v.location > 'eastus'"},
		{"LESS_THAN", "v.location < 'eastus'"},
		{"GREATER_THAN_EQUALS", "v.location >= 'eastus'"},
		{"LESS_THAN_EQUALS", "v.location <= 'eastus'"},
		{"REGEX_COMPARE", "v.location matches regex 'eastus'"},
		{"CONTAINS", "v.location contains 'eastus'"},
	}
	for _, c := range cases {
		kv := &core.KeyValuePair{Key: "v.location", Value: "eastus", Operator: c.operator}
		got, err := compileKeyValuePair(kv)
		if err != nil {
			t.Fatalf("operator %s: unexpected error: %v", c.operator, err)
		}
		if got != c.want {
			t.Errorf("operator %s: got %q, want %q", c.operator, got, c.want)
		}
	}
}

func TestCompileKeyValuePair_Negated(t *testing.T) {
	kv := &core.KeyValuePair{Key: "v.location", Value: "eastus", Operator: "EQUALS", IsNegated: true}
	got, err := compileKeyValuePair(kv)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "not(v.location == 'eastus')"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileKeyValuePair_IntValue(t *testing.T) {
	kv := &core.KeyValuePair{Key: "d.sizeGB", Value: 128, Operator: "GREATER_THAN"}
	got, err := compileKeyValuePair(kv)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "d.sizeGB > 128"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileKeyValuePair_BoolValue(t *testing.T) {
	kv := &core.KeyValuePair{Key: "v.enabled", Value: true, Operator: "EQUALS"}
	got, err := compileKeyValuePair(kv)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "v.enabled == true"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileKeyValuePair_NilEquals(t *testing.T) {
	kv := &core.KeyValuePair{Key: "v.tags", Value: nil, Operator: "EQUALS"}
	got, err := compileKeyValuePair(kv)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "isnull(v.tags)"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileKeyValuePair_NilNotEquals(t *testing.T) {
	kv := &core.KeyValuePair{Key: "v.tags", Value: nil, Operator: "NOT_EQUALS"}
	got, err := compileKeyValuePair(kv)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "isnotnull(v.tags)"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileKeyValuePair_NilWithUnsupportedOperator(t *testing.T) {
	kv := &core.KeyValuePair{Key: "v.tags", Value: nil, Operator: "GREATER_THAN"}
	_, err := compileKeyValuePair(kv)
	if err == nil {
		t.Fatal("expected error for nil combined with GREATER_THAN, got nil")
	}
}

func TestCompileKeyValuePair_StringEscaping(t *testing.T) {
	kv := &core.KeyValuePair{Key: "v.name", Value: `O'Brien`, Operator: "EQUALS"}
	got, err := compileKeyValuePair(kv)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := `v.name == 'O\'Brien'`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileInlineProperty_PrependsVarName(t *testing.T) {
	prop := &core.Property{Key: "name", Value: "nginx"}
	got, err := compileInlineProperty("v", prop)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "v.name == 'nginx'"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileKeyValuePair_TemporalDatetimeLiteral(t *testing.T) {
	kv := &core.KeyValuePair{
		Key:      "v.createdAt",
		Operator: "GREATER_THAN",
		Value:    &core.TemporalExpression{Function: "datetime", Argument: "2026-01-01T00:00:00Z"},
	}
	got, err := compileKeyValuePair(kv)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "v.createdAt > datetime(2026-01-01T00:00:00Z)"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileKeyValuePair_TemporalAgoHours(t *testing.T) {
	kv := &core.KeyValuePair{
		Key:      "v.createdAt",
		Operator: "GREATER_THAN",
		Value: &core.TemporalExpression{
			Function:  "datetime",
			Operation: "-",
			RightExpr: &core.TemporalExpression{Function: "duration", Argument: "PT24H"},
		},
	}
	got, err := compileKeyValuePair(kv)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "v.createdAt > ago(24h)"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileKeyValuePair_TemporalAgoDays(t *testing.T) {
	kv := &core.KeyValuePair{
		Key:      "v.createdAt",
		Operator: "GREATER_THAN",
		Value: &core.TemporalExpression{
			Function:  "datetime",
			Operation: "-",
			RightExpr: &core.TemporalExpression{Function: "duration", Argument: "P7D"},
		},
	}
	got, err := compileKeyValuePair(kv)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "v.createdAt > ago(7d)"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompileKeyValuePair_TemporalUnsupportedShape(t *testing.T) {
	kv := &core.KeyValuePair{
		Key:      "v.createdAt",
		Operator: "GREATER_THAN",
		Value: &core.TemporalExpression{
			Function:  "duration",
			Argument:  "PT1H",
			Operation: "+",
			RightExpr: &core.TemporalExpression{Function: "duration", Argument: "PT1H"},
		},
	}
	_, err := compileKeyValuePair(kv)
	if err == nil {
		t.Fatal("expected error for an unsupported temporal shape, got nil")
	}
}

func TestCompileKeyValuePair_UnsupportedValueType(t *testing.T) {
	kv := &core.KeyValuePair{Key: "v.x", Value: []string{"a"}, Operator: "EQUALS"}
	_, err := compileKeyValuePair(kv)
	if err == nil {
		t.Fatal("expected error for an unsupported value type, got nil")
	}
}
