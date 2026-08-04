package main

import (
	"bytes"
	"testing"

	"github.com/TrimTechBr/cyphercloud/pkg/config"
)

// Both tests call RunE directly rather than cmd.Execute(): cobra's ExecuteC always redirects
// execution to c.Root() when c.HasParent() is true (see spf13/cobra command.go), so calling
// Execute() on a subcommand silently ignores that subcommand's own SetArgs and runs rootCmd
// against os.Args instead — which, under `go test`, never matches "azure"/"prod" and just prints
// root usage with a nil error. Driving RunE directly exercises the actual subcommand logic.
func TestConfigSetCloudCmd_WritesConfig(t *testing.T) {
	dir := t.TempDir()
	origGlobalConfigPathFunc := globalConfigPathFunc
	globalConfigPathFunc = func() (string, error) { return dir + "/config", nil }
	defer func() { globalConfigPathFunc = origGlobalConfigPathFunc }()

	var out bytes.Buffer
	configSetCloudCmd.SetOut(&out)
	configSetCloudCmd.SetErr(&out)
	if err := configSetCloudCmd.RunE(configSetCloudCmd, []string{"azure"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	cfg, err := config.Load(dir + "/config")
	if err != nil {
		t.Fatalf("loading written config: %v", err)
	}
	if cfg.Current != "azure/default" {
		t.Errorf("cfg.Current = %q, want %q", cfg.Current, "azure/default")
	}
}

func TestConfigSetProfileCmd_ErrorsWithNoCloudYet(t *testing.T) {
	dir := t.TempDir()
	origGlobalConfigPathFunc := globalConfigPathFunc
	globalConfigPathFunc = func() (string, error) { return dir + "/config", nil }
	defer func() { globalConfigPathFunc = origGlobalConfigPathFunc }()

	var out bytes.Buffer
	configSetProfileCmd.SetOut(&out)
	configSetProfileCmd.SetErr(&out)
	if err := configSetProfileCmd.RunE(configSetProfileCmd, []string{"prod"}); err == nil {
		t.Fatal("expected error when no cloud is configured yet, got nil")
	}
}
