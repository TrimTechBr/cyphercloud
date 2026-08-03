package main

import (
	"bytes"
	"testing"
)

func TestConfigSetCloudCmd_WritesConfig(t *testing.T) {
	dir := t.TempDir()
	origGlobalConfigPathFunc := globalConfigPathFunc
	globalConfigPathFunc = func() (string, error) { return dir + "/config", nil }
	defer func() { globalConfigPathFunc = origGlobalConfigPathFunc }()

	cmd := configSetCloudCmd
	cmd.SetArgs([]string{"azure"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestConfigSetProfileCmd_ErrorsWithNoCloudYet(t *testing.T) {
	dir := t.TempDir()
	origGlobalConfigPathFunc := globalConfigPathFunc
	globalConfigPathFunc = func() (string, error) { return dir + "/config", nil }
	defer func() { globalConfigPathFunc = origGlobalConfigPathFunc }()

	cmd := configSetProfileCmd
	cmd.SetArgs([]string{"prod"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err == nil {
		t.Fatal("expected error when no cloud is configured yet, got nil")
	}
}
