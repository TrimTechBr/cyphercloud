package config_test

import (
	"os"
	"path/filepath"
	"slices"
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
	if !slices.Equal(prod.SubscriptionFilter, want) {
		t.Fatalf("SubscriptionFilter = %v, want %v", prod.SubscriptionFilter, want)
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

func TestLoad_UnreadableFile_ReturnsError(t *testing.T) {
	// A directory can't be read as a file on any platform, which gives us a portable way to
	// exercise Load's non-IsNotExist error branch without relying on OS-specific permission
	// bits (chmod is unreliable for this on Windows).
	dir := t.TempDir()

	_, err := config.Load(dir)
	if err == nil {
		t.Fatal("expected an error when the config path is a directory, got nil")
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
