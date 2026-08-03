package config

import (
	"os"
	"path/filepath"
)

// GlobalConfigPath returns the path to the user's global CypherCloud config file
// (<home>/.cyphercloud/config), resolving the home directory via os.UserHomeDir().
func GlobalConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".cyphercloud", "config"), nil
}
