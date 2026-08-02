# Provider Interface & Config System Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the cloud-agnostic `Provider` interface (Tier 1 required + Tier 2 optional native
query) and the `Config` system (precedence-resolved cloud/profile selection, dynamic scope
resolution) that every later CypherCloud provider and the CLI will build on.

**Architecture:** Two new, independent packages. `pkg/provider` holds the interface contract plus
a fake implementation used for testing (no real cloud SDK yet). `pkg/config` holds the config file
schema, precedence resolution across flags/env/files, and scope resolution (matching a query's
`IN` clause against discovered scopes). Neither package talks to a real cloud in this plan — that's
the next sub-project.

**Tech Stack:** Go 1.24 (existing module), `gopkg.in/yaml.v3` (new dependency, added in Task 2).

## Global Constraints

- Module path is `github.com/avitaltamir/cyphernetes` (unchanged from the current fork) — all new
  packages import under this path.
- Replacing `pkg/provider/interface.go` breaks compilation of `pkg/provider/apiserver/` and
  everything depending on the old Kubernetes-flavored `Provider` interface. This is expected per
  the design spec's migration note — **do not** attempt to fix or update `pkg/provider/apiserver/`
  in this plan. It is removed in a separate, later sub-project.
- Config's `current` field format is `"<cloud>/<profile>"` (e.g. `"azure/prod"`), split on the
  first `/`.
- When a cloud is selected via `--cloud` flag or `CYPHERCLOUD_CLOUD` env var without an explicit
  profile, the profile defaults to the literal string `"default"`.
- No mutation capability anywhere in this plan (no Create/Update/Delete on any type).

## File Structure

- `pkg/provider/interface.go` — the `Provider` (Tier 1) and `NativeGraphQuerier` (Tier 2)
  interfaces, plus their supporting types (`ResourceRef`, `ScopeInfo`, `Scope`, `CompiledQuery`,
  `QueryResult`). Replaces the existing file entirely.
- `pkg/provider/fake/fake.go` — a configurable fake implementing both interfaces, for use in this
  plan's own tests and reused by later plans.
- `pkg/provider/fake/fake_test.go` — proves the fake satisfies both interfaces and behaves as
  configured.
- `pkg/config/config.go` — `Config`, `CloudConfig`, `ProfileConfig` structs and `Load`.
- `pkg/config/config_test.go` — tests for `Load`.
- `pkg/config/resolve.go` — `Selection`, `ResolveOptions`, `Resolve` (the flag/env/file precedence
  chain).
- `pkg/config/resolve_test.go` — tests for `Resolve`.
- `pkg/config/scope.go` — `ResolveScope` (matches an `IN` clause's requested names, or the
  no-`IN` default, against discovered scopes and the profile's filter).
- `pkg/config/scope_test.go` — tests for `ResolveScope`.

---

### Task 1: Provider interface and fake implementation

**Files:**
- Create: `pkg/provider/interface.go` (replaces existing content)
- Create: `pkg/provider/fake/fake.go`
- Test: `pkg/provider/fake/fake_test.go`

**Interfaces:**
- Consumes: nothing (foundational).
- Produces: package `provider` with types `Provider`, `NativeGraphQuerier`, `ResourceRef`,
  `ScopeInfo`, `Scope{Contexts []string}`, `CompiledQuery{Raw string; Scope Scope}`,
  `QueryResult{Rows []map[string]any}`. Package `provider/fake` with type `fake.Provider` (struct
  of injectable funcs) implementing both interfaces.

- [ ] **Step 1: Write the interface file**

This step has no test of its own — a Go interface can't be exercised until something implements
it. Step 2 onward proves it's implementable.

```go
// pkg/provider/interface.go
package provider

import "encoding/json"

// ResourceRef is a single resource as returned by a cloud, in its native JSON shape.
type ResourceRef struct {
	Type string // canonical resource type, e.g. "Microsoft.Compute/virtualMachines"
	Data json.RawMessage
}

// ScopeInfo describes one queryable scope within a cloud (an Azure subscription, an AWS
// account, a GCP project).
type ScopeInfo struct {
	ID          string
	DisplayName string
}

// Scope is the resolved set of scopes a query executes against.
type Scope struct {
	Contexts []string
}

// Provider is the Tier 1 contract. Every cloud implementation must satisfy this, whether or
// not it also has a native query engine.
type Provider interface {
	// ResolveResourceType maps a user-typed kind (e.g. "vm") to the cloud's canonical
	// resource type string.
	ResolveResourceType(kind string) (string, error)

	// ListResources is the generic fallback path: fetch resources of a type within a scope.
	ListResources(resourceType string, scope Scope) ([]ResourceRef, error)

	// ListScopes discovers the scopes (subscriptions/accounts/projects) the active
	// credential can access.
	ListScopes() ([]ScopeInfo, error)
}

// NativeGraphQuerier is the Tier 2, optional capability. A provider implements this only if
// the cloud has a query engine capable of joining across resource types and across scopes
// in a single call.
type NativeGraphQuerier interface {
	NativeQuery(query CompiledQuery) (QueryResult, error)
}

// CompiledQuery is a query compiled from the AST into a cloud-native query language, along
// with the scope it should run against.
type CompiledQuery struct {
	Raw   string
	Scope Scope
}

// QueryResult is the generic tabular result of a NativeQuery call.
type QueryResult struct {
	Rows []map[string]any
}
```

- [ ] **Step 2: Write the failing test for the fake**

```go
// pkg/provider/fake/fake_test.go
package fake_test

import (
	"testing"

	"github.com/avitaltamir/cyphernetes/pkg/provider"
	"github.com/avitaltamir/cyphernetes/pkg/provider/fake"
)

var (
	_ provider.Provider           = (*fake.Provider)(nil)
	_ provider.NativeGraphQuerier = (*fake.Provider)(nil)
)

func TestFakeProvider_ListScopes(t *testing.T) {
	p := &fake.Provider{
		ListScopesFunc: func() ([]provider.ScopeInfo, error) {
			return []provider.ScopeInfo{{ID: "sub-1", DisplayName: "prod-sub"}}, nil
		},
	}

	scopes, err := p.ListScopes()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(scopes) != 1 || scopes[0].DisplayName != "prod-sub" {
		t.Fatalf("got %+v, want one scope with DisplayName prod-sub", scopes)
	}
}

func TestFakeProvider_AsNativeGraphQuerier(t *testing.T) {
	p := &fake.Provider{
		NativeQueryFunc: func(query provider.CompiledQuery) (provider.QueryResult, error) {
			return provider.QueryResult{Rows: []map[string]any{{"name": "vm1"}}}, nil
		},
	}

	var pr provider.Provider = p
	nq, ok := pr.(provider.NativeGraphQuerier)
	if !ok {
		t.Fatal("expected fake.Provider to implement NativeGraphQuerier")
	}

	result, err := nq.NativeQuery(provider.CompiledQuery{Raw: "Resources | limit 1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.Rows) != 1 || result.Rows[0]["name"] != "vm1" {
		t.Fatalf("got %+v, want one row with name vm1", result.Rows)
	}
}
```

- [ ] **Step 3: Run the test to verify it fails**

Run: `go test ./pkg/provider/fake/...`
Expected: FAIL — `package fake is not a package` / `undefined: fake.Provider` (the `fake` package
doesn't exist yet).

- [ ] **Step 4: Write the fake implementation**

```go
// pkg/provider/fake/fake.go
package fake

import "github.com/avitaltamir/cyphernetes/pkg/provider"

// Provider is a configurable fake implementation of provider.Provider and
// provider.NativeGraphQuerier, for use in tests. Set only the func fields a given test needs;
// calling an unset func will panic with a nil-pointer error, which is a clear signal the test
// exercised a path it didn't configure.
type Provider struct {
	ResolveResourceTypeFunc func(kind string) (string, error)
	ListResourcesFunc       func(resourceType string, scope provider.Scope) ([]provider.ResourceRef, error)
	ListScopesFunc          func() ([]provider.ScopeInfo, error)
	NativeQueryFunc         func(query provider.CompiledQuery) (provider.QueryResult, error)
}

func (p *Provider) ResolveResourceType(kind string) (string, error) {
	return p.ResolveResourceTypeFunc(kind)
}

func (p *Provider) ListResources(resourceType string, scope provider.Scope) ([]provider.ResourceRef, error) {
	return p.ListResourcesFunc(resourceType, scope)
}

func (p *Provider) ListScopes() ([]provider.ScopeInfo, error) {
	return p.ListScopesFunc()
}

func (p *Provider) NativeQuery(query provider.CompiledQuery) (provider.QueryResult, error) {
	return p.NativeQueryFunc(query)
}
```

- [ ] **Step 5: Run the test to verify it passes**

Run: `go test ./pkg/provider/fake/...`
Expected: PASS (2 tests)

- [ ] **Step 6: Commit**

```bash
git add pkg/provider/interface.go pkg/provider/fake/fake.go pkg/provider/fake/fake_test.go
git commit -m "feat(provider): add cloud-agnostic Provider interface and fake

Replaces the Kubernetes-flavored Provider contract with a two-tier
interface: Provider (Tier 1, required) and NativeGraphQuerier (Tier 2,
optional capability for clouds with a native cross-resource query
engine). Breaks pkg/provider/apiserver compilation as expected — that
package is removed in a later sub-project."
```

---

### Task 2: Config structs and file loading

**Files:**
- Create: `pkg/config/config.go`
- Test: `pkg/config/config_test.go`

**Interfaces:**
- Consumes: nothing from Task 1.
- Produces: `Config{Current string; Clouds map[string]CloudConfig}`,
  `CloudConfig{DefaultProfile string; Profiles map[string]ProfileConfig}`,
  `ProfileConfig{SubscriptionFilter []string}`, `func Load(path string) (*Config, error)`.

- [ ] **Step 1: Add the YAML dependency**

Run: `go get gopkg.in/yaml.v3`

- [ ] **Step 2: Write the failing test**

```go
// pkg/config/config_test.go
package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/avitaltamir/cyphernetes/pkg/config"
)

func TestLoad_ValidConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config")
	content := `
current: azure/prod
clouds:
  azure:
    default_profile: prod
    profiles:
      prod:
        subscription_filter:
          - sub-1
          - sub-2
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("writing test config: %v", err)
	}

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Current != "azure/prod" {
		t.Errorf("Current = %q, want %q", cfg.Current, "azure/prod")
	}

	azure, ok := cfg.Clouds["azure"]
	if !ok {
		t.Fatal("expected clouds.azure to be present")
	}
	if azure.DefaultProfile != "prod" {
		t.Errorf("DefaultProfile = %q, want %q", azure.DefaultProfile, "prod")
	}

	prod, ok := azure.Profiles["prod"]
	if !ok {
		t.Fatal("expected profiles.prod to be present")
	}
	want := []string{"sub-1", "sub-2"}
	if len(prod.SubscriptionFilter) != len(want) {
		t.Fatalf("SubscriptionFilter = %v, want %v", prod.SubscriptionFilter, want)
	}
	for i, v := range want {
		if prod.SubscriptionFilter[i] != v {
			t.Fatalf("SubscriptionFilter = %v, want %v", prod.SubscriptionFilter, want)
		}
	}
}

func TestLoad_MissingFile(t *testing.T) {
	cfg, err := config.Load(filepath.Join(t.TempDir(), "does-not-exist"))
	if err != nil {
		t.Fatalf("unexpected error for missing file: %v", err)
	}
	if cfg.Current != "" {
		t.Errorf("Current = %q, want empty for missing file", cfg.Current)
	}
}

func TestLoad_MalformedYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config")
	if err := os.WriteFile(path, []byte("current: [this is not valid: yaml"), 0o600); err != nil {
		t.Fatalf("writing test config: %v", err)
	}

	_, err := config.Load(path)
	if err == nil {
		t.Fatal("expected an error for malformed YAML, got nil")
	}
}
```

- [ ] **Step 3: Run the test to verify it fails**

Run: `go test ./pkg/config/...`
Expected: FAIL — `undefined: config.Load` (package `config` doesn't exist yet).

- [ ] **Step 4: Write the implementation**

```go
// pkg/config/config.go
package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// Config is the root of the CypherCloud config file (~/.cyphercloud/config or
// ./.cyphercloud/config).
type Config struct {
	Current string                 `yaml:"current"` // "<cloud>/<profile>", e.g. "azure/prod"
	Clouds  map[string]CloudConfig `yaml:"clouds"`
}

type CloudConfig struct {
	DefaultProfile string                   `yaml:"default_profile"`
	Profiles       map[string]ProfileConfig `yaml:"profiles"`
}

type ProfileConfig struct {
	// SubscriptionFilter restricts scope discovery to these IDs. Empty means "discover
	// everything the active credential can access" — the common case.
	SubscriptionFilter []string `yaml:"subscription_filter,omitempty"`
}

// Load reads and parses a config file at path. A missing file is a valid state — the caller
// falls back to the next source in the precedence chain — so Load returns a zero-value
// Config, not an error, when the file does not exist.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &Config{}, nil
		}
		return nil, fmt.Errorf("reading config file %s: %w", path, err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config file %s: %w", path, err)
	}

	return &cfg, nil
}
```

- [ ] **Step 5: Run the test to verify it passes**

Run: `go test ./pkg/config/...`
Expected: PASS (3 tests)

- [ ] **Step 6: Commit**

```bash
git add go.mod go.sum pkg/config/config.go pkg/config/config_test.go
git commit -m "feat(config): add Config schema and file loading"
```

---

### Task 3: Cloud/profile precedence resolution

**Files:**
- Create: `pkg/config/resolve.go`
- Test: `pkg/config/resolve_test.go`

**Interfaces:**
- Consumes: Task 2's `Load(path string) (*Config, error)`.
- Produces: `Selection{Cloud, Profile string}`,
  `ResolveOptions{CloudFlag, ProfileFlag string; Getenv func(string) string; LocalPath, GlobalPath string}`,
  `func Resolve(opts ResolveOptions) (Selection, error)`.

- [ ] **Step 1: Write the failing test**

```go
// pkg/config/resolve_test.go
package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/avitaltamir/cyphernetes/pkg/config"
)

func TestResolve_FlagWins(t *testing.T) {
	sel, err := config.Resolve(config.ResolveOptions{
		CloudFlag:   "azure",
		ProfileFlag: "prod",
		Getenv:      func(string) string { return "should-not-be-used" },
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sel.Cloud != "azure" || sel.Profile != "prod" {
		t.Fatalf("got %+v, want {azure prod}", sel)
	}
}

func TestResolve_FlagCloudWithoutProfile_DefaultsProfile(t *testing.T) {
	sel, err := config.Resolve(config.ResolveOptions{
		CloudFlag: "azure",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sel.Cloud != "azure" || sel.Profile != "default" {
		t.Fatalf("got %+v, want {azure default}", sel)
	}
}

func TestResolve_EnvVarUsedWhenNoFlag(t *testing.T) {
	env := map[string]string{
		"CYPHERCLOUD_CLOUD":   "aws",
		"CYPHERCLOUD_PROFILE": "dev",
	}
	sel, err := config.Resolve(config.ResolveOptions{
		Getenv: func(key string) string { return env[key] },
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sel.Cloud != "aws" || sel.Profile != "dev" {
		t.Fatalf("got %+v, want {aws dev}", sel)
	}
}

func TestResolve_LocalConfigUsedWhenNoFlagOrEnv(t *testing.T) {
	dir := t.TempDir()
	local := filepath.Join(dir, "local-config")
	if err := os.WriteFile(local, []byte("current: azure/prod\n"), 0o600); err != nil {
		t.Fatalf("writing local config: %v", err)
	}

	sel, err := config.Resolve(config.ResolveOptions{
		Getenv:    func(string) string { return "" },
		LocalPath: local,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sel.Cloud != "azure" || sel.Profile != "prod" {
		t.Fatalf("got %+v, want {azure prod}", sel)
	}
}

func TestResolve_GlobalConfigUsedWhenLocalMissing(t *testing.T) {
	dir := t.TempDir()
	global := filepath.Join(dir, "global-config")
	if err := os.WriteFile(global, []byte("current: gcp/main\n"), 0o600); err != nil {
		t.Fatalf("writing global config: %v", err)
	}

	sel, err := config.Resolve(config.ResolveOptions{
		Getenv:     func(string) string { return "" },
		LocalPath:  filepath.Join(dir, "does-not-exist"),
		GlobalPath: global,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sel.Cloud != "gcp" || sel.Profile != "main" {
		t.Fatalf("got %+v, want {gcp main}", sel)
	}
}

func TestResolve_NoSourceConfigured_ReturnsError(t *testing.T) {
	_, err := config.Resolve(config.ResolveOptions{
		Getenv: func(string) string { return "" },
	})
	if err == nil {
		t.Fatal("expected an error when no cloud is configured, got nil")
	}
}

func TestResolve_InvalidCurrentFormat_ReturnsError(t *testing.T) {
	dir := t.TempDir()
	local := filepath.Join(dir, "local-config")
	if err := os.WriteFile(local, []byte("current: azure-without-slash\n"), 0o600); err != nil {
		t.Fatalf("writing local config: %v", err)
	}

	_, err := config.Resolve(config.ResolveOptions{
		Getenv:    func(string) string { return "" },
		LocalPath: local,
	})
	if err == nil {
		t.Fatal("expected an error for invalid 'current' format, got nil")
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./pkg/config/... -run TestResolve`
Expected: FAIL — `undefined: config.Resolve` / `undefined: config.ResolveOptions`

- [ ] **Step 3: Write the implementation**

```go
// pkg/config/resolve.go
package config

import (
	"fmt"
	"os"
	"strings"
)

// Selection is the resolved {cloud, profile} for a CLI invocation.
type Selection struct {
	Cloud   string
	Profile string
}

// ResolveOptions carries the raw inputs Resolve considers, highest precedence first.
type ResolveOptions struct {
	CloudFlag   string               // --cloud, empty if not passed
	ProfileFlag string               // --profile, empty if not passed
	Getenv      func(string) string  // injected for testability; nil means use os.Getenv
	LocalPath   string               // ./.cyphercloud/config
	GlobalPath  string               // ~/.cyphercloud/config
}

const defaultProfileName = "default"

// Resolve determines which cloud and profile a CLI invocation should use, following the
// precedence: --cloud/--profile flags, then CYPHERCLOUD_CLOUD/CYPHERCLOUD_PROFILE env vars,
// then the local config file's `current`, then the global config file's `current`. If a
// cloud is selected via flag or env var without an explicit profile, the profile defaults
// to "default".
func Resolve(opts ResolveOptions) (Selection, error) {
	getenv := opts.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}

	if opts.CloudFlag != "" {
		profile := opts.ProfileFlag
		if profile == "" {
			profile = defaultProfileName
		}
		return Selection{Cloud: opts.CloudFlag, Profile: profile}, nil
	}

	if envCloud := getenv("CYPHERCLOUD_CLOUD"); envCloud != "" {
		profile := getenv("CYPHERCLOUD_PROFILE")
		if profile == "" {
			profile = defaultProfileName
		}
		return Selection{Cloud: envCloud, Profile: profile}, nil
	}

	if sel, ok, err := resolveFromFile(opts.LocalPath); err != nil {
		return Selection{}, err
	} else if ok {
		return sel, nil
	}

	if sel, ok, err := resolveFromFile(opts.GlobalPath); err != nil {
		return Selection{}, err
	} else if ok {
		return sel, nil
	}

	return Selection{}, fmt.Errorf("no cloud configured — use --cloud or run 'cyphercloud config set-cloud <cloud>'")
}

func resolveFromFile(path string) (Selection, bool, error) {
	if path == "" {
		return Selection{}, false, nil
	}

	cfg, err := Load(path)
	if err != nil {
		return Selection{}, false, err
	}

	if cfg.Current == "" {
		return Selection{}, false, nil
	}

	cloud, profile, err := splitCurrent(cfg.Current)
	if err != nil {
		return Selection{}, false, fmt.Errorf("config file %s: %w", path, err)
	}

	return Selection{Cloud: cloud, Profile: profile}, true, nil
}

func splitCurrent(current string) (cloud, profile string, err error) {
	parts := strings.SplitN(current, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("invalid 'current' value %q, expected format 'cloud/profile'", current)
	}
	return parts[0], parts[1], nil
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./pkg/config/... -run TestResolve`
Expected: PASS (7 tests)

- [ ] **Step 5: Commit**

```bash
git add pkg/config/resolve.go pkg/config/resolve_test.go
git commit -m "feat(config): add cloud/profile precedence resolution"
```

---

### Task 4: Scope resolution

**Files:**
- Create: `pkg/config/scope.go`
- Test: `pkg/config/scope_test.go`

**Interfaces:**
- Consumes: Task 1's `provider.ScopeInfo{ID, DisplayName string}` and
  `provider.Scope{Contexts []string}`; Task 2's `ProfileConfig{SubscriptionFilter []string}`.
- Produces: `func ResolveScope(discovered []provider.ScopeInfo, profile ProfileConfig, requested []string) (provider.Scope, error)`.

- [ ] **Step 1: Write the failing test**

```go
// pkg/config/scope_test.go
package config_test

import (
	"testing"

	"github.com/avitaltamir/cyphernetes/pkg/config"
	"github.com/avitaltamir/cyphernetes/pkg/provider"
)

func discoveredFixture() []provider.ScopeInfo {
	return []provider.ScopeInfo{
		{ID: "id-1", DisplayName: "prod-sub"},
		{ID: "id-2", DisplayName: "shared-sub"},
		{ID: "id-3", DisplayName: "sandbox-sub"},
	}
}

func TestResolveScope_NoRequested_ReturnsAllDiscovered(t *testing.T) {
	scope, err := config.ResolveScope(discoveredFixture(), config.ProfileConfig{}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"id-1", "id-2", "id-3"}
	if len(scope.Contexts) != len(want) {
		t.Fatalf("Contexts = %v, want %v", scope.Contexts, want)
	}
	for i, v := range want {
		if scope.Contexts[i] != v {
			t.Fatalf("Contexts = %v, want %v", scope.Contexts, want)
		}
	}
}

func TestResolveScope_NoRequested_RespectsFilter(t *testing.T) {
	profile := config.ProfileConfig{SubscriptionFilter: []string{"id-1", "id-3"}}
	scope, err := config.ResolveScope(discoveredFixture(), profile, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"id-1", "id-3"}
	if len(scope.Contexts) != len(want) {
		t.Fatalf("Contexts = %v, want %v", scope.Contexts, want)
	}
	for i, v := range want {
		if scope.Contexts[i] != v {
			t.Fatalf("Contexts = %v, want %v", scope.Contexts, want)
		}
	}
}

func TestResolveScope_RequestedByDisplayName(t *testing.T) {
	scope, err := config.ResolveScope(discoveredFixture(), config.ProfileConfig{}, []string{"prod-sub", "shared-sub"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"id-1", "id-2"}
	if len(scope.Contexts) != len(want) {
		t.Fatalf("Contexts = %v, want %v", scope.Contexts, want)
	}
	for i, v := range want {
		if scope.Contexts[i] != v {
			t.Fatalf("Contexts = %v, want %v", scope.Contexts, want)
		}
	}
}

func TestResolveScope_RequestedByRawID(t *testing.T) {
	scope, err := config.ResolveScope(discoveredFixture(), config.ProfileConfig{}, []string{"id-2"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(scope.Contexts) != 1 || scope.Contexts[0] != "id-2" {
		t.Fatalf("Contexts = %v, want [id-2]", scope.Contexts)
	}
}

func TestResolveScope_UnknownName_ReturnsError(t *testing.T) {
	_, err := config.ResolveScope(discoveredFixture(), config.ProfileConfig{}, []string{"does-not-exist"})
	if err == nil {
		t.Fatal("expected an error for an unknown scope name, got nil")
	}
}

func TestResolveScope_RequestedNameExcludedByFilter_ReturnsError(t *testing.T) {
	profile := config.ProfileConfig{SubscriptionFilter: []string{"id-1"}}
	_, err := config.ResolveScope(discoveredFixture(), profile, []string{"shared-sub"})
	if err == nil {
		t.Fatal("expected an error when the requested scope is excluded by the filter, got nil")
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./pkg/config/... -run TestResolveScope`
Expected: FAIL — `undefined: config.ResolveScope`

- [ ] **Step 3: Write the implementation**

```go
// pkg/config/scope.go
package config

import (
	"fmt"
	"strings"

	"github.com/avitaltamir/cyphernetes/pkg/provider"
)

// ResolveScope determines which scopes a query should run against, given the scopes
// discovered from the cloud, the active profile's optional filter, and any scope names
// requested by the query's `IN` clause.
//
// If requested is empty, the result is every discovered scope that survives the filter.
// If requested is non-empty, each name is matched against the filtered scopes by
// DisplayName first, then by ID — this lets a query use either a human-friendly name or a
// raw ID for a scope that isn't in the filter's alias set.
func ResolveScope(discovered []provider.ScopeInfo, profile ProfileConfig, requested []string) (provider.Scope, error) {
	available := applyFilter(discovered, profile.SubscriptionFilter)

	if len(requested) == 0 {
		scope := provider.Scope{}
		for _, s := range available {
			scope.Contexts = append(scope.Contexts, s.ID)
		}
		return scope, nil
	}

	scope := provider.Scope{}
	for _, name := range requested {
		id, ok := findByNameOrID(available, name)
		if !ok {
			return provider.Scope{}, fmt.Errorf("scope %q not found — available: %s", name, availableNames(available))
		}
		scope.Contexts = append(scope.Contexts, id)
	}
	return scope, nil
}

func applyFilter(discovered []provider.ScopeInfo, filter []string) []provider.ScopeInfo {
	if len(filter) == 0 {
		return discovered
	}

	allowed := make(map[string]bool, len(filter))
	for _, id := range filter {
		allowed[id] = true
	}

	var filtered []provider.ScopeInfo
	for _, s := range discovered {
		if allowed[s.ID] {
			filtered = append(filtered, s)
		}
	}
	return filtered
}

func findByNameOrID(scopes []provider.ScopeInfo, name string) (id string, found bool) {
	for _, s := range scopes {
		if s.DisplayName == name {
			return s.ID, true
		}
	}
	for _, s := range scopes {
		if s.ID == name {
			return s.ID, true
		}
	}
	return "", false
}

func availableNames(scopes []provider.ScopeInfo) string {
	names := make([]string, len(scopes))
	for i, s := range scopes {
		names[i] = s.DisplayName
	}
	return strings.Join(names, ", ")
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./pkg/config/... -run TestResolveScope`
Expected: PASS (6 tests)

- [ ] **Step 5: Run the full package test suite**

Run: `go test ./pkg/provider/... ./pkg/config/...`
Expected: PASS (all tests from Tasks 1–4)

- [ ] **Step 6: Commit**

```bash
git add pkg/config/scope.go pkg/config/scope_test.go
git commit -m "feat(config): add IN-clause scope resolution against discovered scopes"
```
