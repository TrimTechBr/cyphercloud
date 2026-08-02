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
