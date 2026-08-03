package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGlobalConfigPath_UsesHomeDir(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("no home directory available in this environment: %v", err)
	}
	got, err := GlobalConfigPath()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := filepath.Join(home, ".cyphercloud", "config")
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
