package executor

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/TrimTechBr/cyphercloud/pkg/compiler/kql"
	"github.com/TrimTechBr/cyphercloud/pkg/config"
	"github.com/TrimTechBr/cyphercloud/pkg/core"
	"github.com/TrimTechBr/cyphercloud/pkg/provider"
)

func TestExecute_HappyPath(t *testing.T) {
	fp := &fakeProvider{
		scopes:       []provider.ScopeInfo{{ID: "sub-1", DisplayName: "Prod"}},
		resolveTypes: map[string]string{"vm": "Microsoft.Compute/virtualMachines"},
		queryResult: provider.QueryResult{Rows: []map[string]any{
			{"v_name": "web-01", "__shape_v_id": "/subscriptions/sub-1/vm1", "__shape_v_name": "web-01"},
		}},
	}
	e := New(fp, config.ProfileConfig{})

	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}},
	}}

	result, err := e.Execute(context.Background(), ast)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fp.lastQuery.Scope.Contexts == nil || fp.lastQuery.Scope.Contexts[0] != "sub-1" {
		t.Errorf("expected scope to include sub-1, got %+v", fp.lastQuery.Scope)
	}
	if len(result.Graph.Nodes) != 1 || result.Graph.Nodes[0].Id != "/subscriptions/sub-1/vm1" {
		t.Errorf("Graph.Nodes = %+v, want one node with the shape id", result.Graph.Nodes)
	}
	if _, ok := result.Data["row_0"].(map[string]any)["__shape_v_id"]; ok {
		t.Error("shape column leaked into Data — must be stripped")
	}
}

func TestExecute_ProviderNotNativeQuerier(t *testing.T) {
	e := New(nonQuerierProvider{}, config.ProfileConfig{})
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}},
	}}
	_, err := e.Execute(context.Background(), ast)
	if err == nil {
		t.Fatal("expected error for a provider that doesn't implement NativeGraphQuerier")
	}
}

func TestExecute_ListScopesError(t *testing.T) {
	fp := &fakeProvider{scopesErr: errors.New("boom")}
	e := New(fp, config.ProfileConfig{})
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}},
	}}
	_, err := e.Execute(context.Background(), ast)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_ScopeResolutionError(t *testing.T) {
	// No scopes discovered at all -> config.ResolveScope errors.
	fp := &fakeProvider{scopes: nil, resolveTypes: map[string]string{"vm": "Microsoft.Compute/virtualMachines"}}
	e := New(fp, config.ProfileConfig{})
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}},
	}}
	_, err := e.Execute(context.Background(), ast)
	if err == nil {
		t.Fatal("expected error for zero discovered scopes, got nil")
	}
}

func TestExecute_CompileError(t *testing.T) {
	// CREATE is always a compile error.
	fp := &fakeProvider{scopes: []provider.ScopeInfo{{ID: "sub-1"}}}
	e := New(fp, config.ProfileConfig{})
	ast := &core.Expression{Clauses: []core.Clause{&core.CreateClause{}}}
	_, err := e.Execute(context.Background(), ast)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_NativeQueryError(t *testing.T) {
	fp := &fakeProvider{
		scopes:       []provider.ScopeInfo{{ID: "sub-1"}},
		resolveTypes: map[string]string{"vm": "Microsoft.Compute/virtualMachines"},
		queryErr:     errors.New("boom"),
	}
	e := New(fp, config.ProfileConfig{})
	ast := &core.Expression{Clauses: []core.Clause{
		&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
		&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}},
	}}
	_, err := e.Execute(context.Background(), ast)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_UsesQueryContextsForScope(t *testing.T) {
	fp := &fakeProvider{
		scopes:       []provider.ScopeInfo{{ID: "sub-1", DisplayName: "Prod"}, {ID: "sub-2", DisplayName: "Staging"}},
		resolveTypes: map[string]string{"vm": "Microsoft.Compute/virtualMachines"},
		queryResult:  provider.QueryResult{Rows: []map[string]any{}},
	}
	e := New(fp, config.ProfileConfig{})
	ast := &core.Expression{
		Contexts: []string{"Staging"},
		Clauses: []core.Clause{
			&core.MatchClause{Nodes: []*core.NodePattern{{ResourceProperties: &core.ResourceProperties{Name: "v", Kind: "vm"}}}},
			&core.ReturnClause{Items: []*core.ReturnItem{{JsonPath: "v.name"}}},
		},
	}
	_, err := e.Execute(context.Background(), ast)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fp.lastQuery.Scope.Contexts) != 1 || fp.lastQuery.Scope.Contexts[0] != "sub-2" {
		t.Errorf("expected scope narrowed to sub-2 (Staging), got %+v", fp.lastQuery.Scope)
	}
}

func TestGetResourceProperties_ReturnsPropertiesColumn(t *testing.T) {
	fp := &fakeProvider{
		scopes:       []provider.ScopeInfo{{ID: "sub-1", DisplayName: "Sub One"}},
		resolveTypes: map[string]string{"vm": "Microsoft.Compute/virtualMachines"},
		queryResult: provider.QueryResult{
			Rows: []map[string]any{
				{"properties": map[string]any{"id": "/subscriptions/sub-1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm1", "name": "vm1", "location": "eastus"}},
			},
		},
	}
	exec := New(fp, config.ProfileConfig{})

	got, err := exec.GetResourceProperties(context.Background(), "vm", "/subscriptions/sub-1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(got, &parsed); err != nil {
		t.Fatalf("result is not valid JSON: %v", err)
	}
	if parsed["name"] != "vm1" {
		t.Errorf("parsed[\"name\"] = %v, want \"vm1\"", parsed["name"])
	}

	// Confirm the query actually asked for the resource group table selection to work
	// correctly and filtered by both type and id.
	if !strings.Contains(fp.lastQuery.Raw, "Resources | where type =~ 'Microsoft.Compute/virtualMachines'") {
		t.Errorf("query text missing expected type filter, got: %s", fp.lastQuery.Raw)
	}
	if !strings.Contains(fp.lastQuery.Raw, "where id =~") {
		t.Errorf("query text missing id filter, got: %s", fp.lastQuery.Raw)
	}
}

func TestGetResourceProperties_ResourceGroupKindUsesResourceContainers(t *testing.T) {
	fp := &fakeProvider{
		scopes:       []provider.ScopeInfo{{ID: "sub-1", DisplayName: "Sub One"}},
		resolveTypes: map[string]string{"resourcegroup": kql.ResourceGroupType},
		queryResult: provider.QueryResult{
			Rows: []map[string]any{{"properties": map[string]any{"name": "rg1"}}},
		},
	}
	exec := New(fp, config.ProfileConfig{})

	_, err := exec.GetResourceProperties(context.Background(), "resourcegroup", "/subscriptions/sub-1/resourceGroups/rg1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(fp.lastQuery.Raw, "ResourceContainers |") {
		t.Errorf("expected query to start with ResourceContainers, got: %s", fp.lastQuery.Raw)
	}
}

func TestGetResourceProperties_NoRows_Errors(t *testing.T) {
	fp := &fakeProvider{
		scopes:       []provider.ScopeInfo{{ID: "sub-1", DisplayName: "Sub One"}},
		resolveTypes: map[string]string{"vm": "Microsoft.Compute/virtualMachines"},
		queryResult:  provider.QueryResult{Rows: nil},
	}
	exec := New(fp, config.ProfileConfig{})

	_, err := exec.GetResourceProperties(context.Background(), "vm", "/subscriptions/sub-1/.../vm-does-not-exist")
	if err == nil {
		t.Fatal("expected an error when no matching resource is found, got nil")
	}
}
