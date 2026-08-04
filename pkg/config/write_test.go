package config

import (
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestSetCurrent_CreatesFreshFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	if err := SetCurrent(path, "azure", "prod"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Current != "azure/prod" {
		t.Errorf("Current = %q, want %q", cfg.Current, "azure/prod")
	}
	if _, ok := cfg.Clouds["azure"]; !ok {
		t.Error("expected Clouds[\"azure\"] to exist")
	}
}

func TestSetCurrent_EmptyProfileUsesCloudDefaultProfile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	// Pre-seed a file declaring a default profile for "azure".
	seed := &Config{Clouds: map[string]CloudConfig{
		"azure": {DefaultProfile: "prod"},
	}}
	writeConfigForTest(t, path, seed)

	if err := SetCurrent(path, "azure", ""); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Current != "azure/prod" {
		t.Errorf("Current = %q, want %q", cfg.Current, "azure/prod")
	}
}

func TestSetCurrent_EmptyProfileFallsBackToLiteralDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	if err := SetCurrent(path, "azure", ""); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Current != "azure/default" {
		t.Errorf("Current = %q, want %q", cfg.Current, "azure/default")
	}
}

func TestSetCurrent_UpdatesExistingFilePreservingOtherClouds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	seed := &Config{
		Current: "azure/staging",
		Clouds: map[string]CloudConfig{
			"azure": {Profiles: map[string]ProfileConfig{
				"staging": {SubscriptionFilter: []string{"sub-1"}},
			}},
		},
	}
	writeConfigForTest(t, path, seed)

	if err := SetCurrent(path, "azure", "prod"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Current != "azure/prod" {
		t.Errorf("Current = %q, want %q", cfg.Current, "azure/prod")
	}
	if _, ok := cfg.Clouds["azure"].Profiles["staging"]; !ok {
		t.Error("expected the pre-existing \"staging\" profile to survive")
	}
}

func TestSetProfile_ChangesProfileKeepingCloud(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	seed := &Config{Current: "azure/staging"}
	writeConfigForTest(t, path, seed)

	if err := SetProfile(path, "prod"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Current != "azure/prod" {
		t.Errorf("Current = %q, want %q", cfg.Current, "azure/prod")
	}
}

func TestSetProfile_ErrorsWithNoCloudSetYet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	err := SetProfile(path, "prod")
	if err == nil {
		t.Fatal("expected error when no cloud is set yet, got nil")
	}
}

func TestSetProfile_ConfigFileWithNoCloudsKey_DoesNotPanic(t *testing.T) {
	// Written as raw bytes, not via yaml.Marshal(&Config{...}) -- Marshal would emit a "clouds:
	// {}" key producing a non-nil empty map, masking the bug: a hand-written or otherwise
	// clouds-less file leaves cfg.Clouds nil after Load, which used to panic in ensureProfile.
	path := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(path, []byte("current: azure/staging\n"), 0o600); err != nil {
		t.Fatalf("writing seed config: %v", err)
	}
	if err := SetProfile(path, "newprofile"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSetCurrent_CreatesMatchingProfileEntry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	if err := SetCurrent(path, "azure", ""); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if _, ok := cfg.Clouds["azure"].Profiles["default"]; !ok {
		t.Error("expected Clouds[\"azure\"].Profiles[\"default\"] to exist")
	}
}

func TestSetCurrent_ThenResolveProfileConfig_Succeeds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	if err := SetCurrent(path, "azure", ""); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	sel, err := Resolve(ResolveOptions{GlobalPath: path})
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if _, err := ResolveProfileConfig(sel, "", path); err != nil {
		t.Errorf("ResolveProfileConfig failed after config set-cloud round-trip: %v", err)
	}
}

func TestSetProfile_CreatesMatchingProfileEntry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	if err := SetCurrent(path, "azure", ""); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := SetProfile(path, "prod"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if _, ok := cfg.Clouds["azure"].Profiles["prod"]; !ok {
		t.Error("expected Clouds[\"azure\"].Profiles[\"prod\"] to exist")
	}
}

// writeConfigForTest marshals cfg to path as this package's own tests' fixture-setup helper --
// mirrors what SetCurrent/SetProfile will do internally, used here only to seed a starting file.
func writeConfigForTest(t *testing.T, path string, cfg *Config) {
	t.Helper()
	data, err := yamlMarshalForTest(cfg)
	if err != nil {
		t.Fatalf("marshaling seed config: %v", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("writing seed config: %v", err)
	}
}

func yamlMarshalForTest(cfg *Config) ([]byte, error) {
	return yaml.Marshal(cfg)
}
