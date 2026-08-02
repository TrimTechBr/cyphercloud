package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/avitaltamir/cyphernetes/pkg/config"
)

func TestResolve_FlagCloudWithoutProfile_UsesLocalDefaultProfile(t *testing.T) {
	dir := t.TempDir()
	local := filepath.Join(dir, "local-config")
	content := `
clouds:
  azure:
    default_profile: prod
`
	if err := os.WriteFile(local, []byte(content), 0o600); err != nil {
		t.Fatalf("writing local config: %v", err)
	}

	sel, err := config.Resolve(config.ResolveOptions{
		CloudFlag: "azure",
		Getenv:    func(string) string { return "" },
		LocalPath: local,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sel.Cloud != "azure" || sel.Profile != "prod" {
		t.Fatalf("got %+v, want {azure prod}", sel)
	}
	if sel.ProfileExplicit {
		t.Fatal("expected ProfileExplicit to be false for a defaulted profile")
	}
}

func TestResolve_FlagCloudWithoutProfile_FallsBackToGlobalDefaultProfile(t *testing.T) {
	dir := t.TempDir()
	local := filepath.Join(dir, "local-config")
	global := filepath.Join(dir, "global-config")
	// Local file exists but doesn't declare the "azure" cloud at all.
	if err := os.WriteFile(local, []byte("clouds:\n  gcp:\n    default_profile: main\n"), 0o600); err != nil {
		t.Fatalf("writing local config: %v", err)
	}
	if err := os.WriteFile(global, []byte("clouds:\n  azure:\n    default_profile: staging\n"), 0o600); err != nil {
		t.Fatalf("writing global config: %v", err)
	}

	sel, err := config.Resolve(config.ResolveOptions{
		CloudFlag:  "azure",
		Getenv:     func(string) string { return "" },
		LocalPath:  local,
		GlobalPath: global,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sel.Cloud != "azure" || sel.Profile != "staging" {
		t.Fatalf("got %+v, want {azure staging}", sel)
	}
}

func TestResolve_FlagCloudWithoutProfile_NoDefaultDeclaredAnywhere_FallsBackToLiteralDefault(t *testing.T) {
	sel, err := config.Resolve(config.ResolveOptions{
		CloudFlag: "azure",
		Getenv:    func(string) string { return "" },
		LocalPath: filepath.Join(t.TempDir(), "does-not-exist"),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sel.Cloud != "azure" || sel.Profile != "default" {
		t.Fatalf("got %+v, want {azure default}", sel)
	}
}

func TestResolve_EnvCloudWithoutProfile_UsesDefaultProfileLookup(t *testing.T) {
	dir := t.TempDir()
	local := filepath.Join(dir, "local-config")
	if err := os.WriteFile(local, []byte("clouds:\n  aws:\n    default_profile: readonly\n"), 0o600); err != nil {
		t.Fatalf("writing local config: %v", err)
	}

	env := map[string]string{"CYPHERCLOUD_CLOUD": "aws"}
	sel, err := config.Resolve(config.ResolveOptions{
		Getenv:    func(key string) string { return env[key] },
		LocalPath: local,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sel.Cloud != "aws" || sel.Profile != "readonly" {
		t.Fatalf("got %+v, want {aws readonly}", sel)
	}
	if sel.ProfileExplicit {
		t.Fatal("expected ProfileExplicit to be false when CYPHERCLOUD_PROFILE is unset")
	}
}

func TestResolveProfileConfig_ExplicitProfile_Matches(t *testing.T) {
	dir := t.TempDir()
	local := filepath.Join(dir, "local-config")
	content := `
clouds:
  azure:
    profiles:
      prod:
        subscription_filter:
          - sub-1
`
	if err := os.WriteFile(local, []byte(content), 0o600); err != nil {
		t.Fatalf("writing local config: %v", err)
	}

	sel := config.Selection{Cloud: "azure", Profile: "prod", ProfileExplicit: true}
	pc, err := config.ResolveProfileConfig(sel, local, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pc.SubscriptionFilter) != 1 || pc.SubscriptionFilter[0] != "sub-1" {
		t.Fatalf("got %+v, want SubscriptionFilter [sub-1]", pc)
	}
}

func TestResolveProfileConfig_ExplicitProfile_MatchesNothing_ReturnsError(t *testing.T) {
	sel := config.Selection{Cloud: "azure", Profile: "typo-profile", ProfileExplicit: true}
	_, err := config.ResolveProfileConfig(sel, filepath.Join(t.TempDir(), "does-not-exist"), "")
	if err == nil {
		t.Fatal("expected an error for an explicit profile that matches nothing anywhere, got nil")
	}
}

func TestResolveProfileConfig_DefaultedProfile_MatchesNothing_NoError(t *testing.T) {
	sel := config.Selection{Cloud: "azure", Profile: "default", ProfileExplicit: false}
	pc, err := config.ResolveProfileConfig(sel, filepath.Join(t.TempDir(), "does-not-exist"), "")
	if err != nil {
		t.Fatalf("unexpected error for a defaulted, undeclared profile: %v", err)
	}
	if len(pc.SubscriptionFilter) != 0 {
		t.Fatalf("got %+v, want zero-value ProfileConfig", pc)
	}
}

func TestResolveProfileConfig_LocalPreferredOverGlobal(t *testing.T) {
	dir := t.TempDir()
	local := filepath.Join(dir, "local-config")
	global := filepath.Join(dir, "global-config")
	if err := os.WriteFile(local, []byte("clouds:\n  azure:\n    profiles:\n      prod:\n        subscription_filter: [local-sub]\n"), 0o600); err != nil {
		t.Fatalf("writing local config: %v", err)
	}
	if err := os.WriteFile(global, []byte("clouds:\n  azure:\n    profiles:\n      prod:\n        subscription_filter: [global-sub]\n"), 0o600); err != nil {
		t.Fatalf("writing global config: %v", err)
	}

	sel := config.Selection{Cloud: "azure", Profile: "prod"}
	pc, err := config.ResolveProfileConfig(sel, local, global)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pc.SubscriptionFilter) != 1 || pc.SubscriptionFilter[0] != "local-sub" {
		t.Fatalf("got %+v, want SubscriptionFilter [local-sub] (local file should win)", pc)
	}
}

func TestResolveProfileConfig_CurrentFileTypo_ReturnsError(t *testing.T) {
	// current: azure/prd names a profile on purpose, same as an explicit --profile flag would —
	// only "prod" is actually declared, so this should be treated as a likely typo, not silently
	// fall back to an unfiltered ProfileConfig.
	dir := t.TempDir()
	local := filepath.Join(dir, "local-config")
	content := `
current: azure/prd
clouds:
  azure:
    profiles:
      prod:
        subscription_filter:
          - sub-1
`
	if err := os.WriteFile(local, []byte(content), 0o600); err != nil {
		t.Fatalf("writing local config: %v", err)
	}

	sel, err := config.Resolve(config.ResolveOptions{
		Getenv:    func(string) string { return "" },
		LocalPath: local,
	})
	if err != nil {
		t.Fatalf("unexpected error resolving selection: %v", err)
	}
	if !sel.ProfileExplicit {
		t.Fatal("expected ProfileExplicit to be true for a profile named by a config file's `current` field")
	}

	if _, err := config.ResolveProfileConfig(sel, local, ""); err == nil {
		t.Fatal("expected an error for a `current:` profile that matches nothing declared, got nil")
	}
}

func TestResolve_FlagCloudWithoutProfile_MalformedLocalConfig_ReturnsError(t *testing.T) {
	dir := t.TempDir()
	local := filepath.Join(dir, "local-config")
	if err := os.WriteFile(local, []byte("clouds: [this is not valid: yaml"), 0o600); err != nil {
		t.Fatalf("writing local config: %v", err)
	}

	_, err := config.Resolve(config.ResolveOptions{
		CloudFlag: "azure",
		Getenv:    func(string) string { return "" },
		LocalPath: local,
	})
	if err == nil {
		t.Fatal("expected an error when the local config file is malformed, got nil")
	}
}

func TestResolveProfileConfig_MalformedLocalConfig_ReturnsError(t *testing.T) {
	dir := t.TempDir()
	local := filepath.Join(dir, "local-config")
	if err := os.WriteFile(local, []byte("clouds: [this is not valid: yaml"), 0o600); err != nil {
		t.Fatalf("writing local config: %v", err)
	}

	sel := config.Selection{Cloud: "azure", Profile: "default"}
	_, err := config.ResolveProfileConfig(sel, local, "")
	if err == nil {
		t.Fatal("expected an error when the local config file is malformed, got nil")
	}
}

func TestResolveProfileConfig_MalformedLocalConfig_DoesNotFallThroughToGlobal(t *testing.T) {
	dir := t.TempDir()
	local := filepath.Join(dir, "local-config")
	global := filepath.Join(dir, "global-config")
	if err := os.WriteFile(local, []byte("clouds: [this is not valid: yaml"), 0o600); err != nil {
		t.Fatalf("writing local config: %v", err)
	}
	if err := os.WriteFile(global, []byte("clouds:\n  azure:\n    profiles:\n      default:\n        subscription_filter: [sub-1]\n"), 0o600); err != nil {
		t.Fatalf("writing global config: %v", err)
	}

	sel := config.Selection{Cloud: "azure", Profile: "default"}
	_, err := config.ResolveProfileConfig(sel, local, global)
	if err == nil {
		t.Fatal("expected the malformed local config to error rather than silently fall through to the global config")
	}
}
