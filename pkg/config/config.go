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
