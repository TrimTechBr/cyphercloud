package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// SetCurrent loads the config at path (a missing file starts fresh, matching Load's own
// behavior), sets Current to "<cloud>/<profile>", ensures Clouds[cloud] exists, and writes the
// result back to path (creating parent directories as needed). An empty profile resolves via
// Clouds[cloud].DefaultProfile if the file already declares one, else the literal "default".
func SetCurrent(path, cloud, profile string) error {
	cfg, err := Load(path)
	if err != nil {
		return err
	}
	if cfg.Clouds == nil {
		cfg.Clouds = make(map[string]CloudConfig)
	}

	if profile == "" {
		if cc, ok := cfg.Clouds[cloud]; ok && cc.DefaultProfile != "" {
			profile = cc.DefaultProfile
		} else {
			profile = defaultProfileName
		}
	}

	cfg.Current = fmt.Sprintf("%s/%s", cloud, profile)
	if _, ok := cfg.Clouds[cloud]; !ok {
		cfg.Clouds[cloud] = CloudConfig{}
	}

	return writeConfig(path, cfg)
}

// SetProfile changes only the profile half of Current, keeping the existing cloud. Errors if
// Current has no cloud set yet -- there is nothing to attach the new profile to.
func SetProfile(path, profile string) error {
	cfg, err := Load(path)
	if err != nil {
		return err
	}
	if cfg.Current == "" {
		return fmt.Errorf("no cloud configured yet — run 'cyphercloud config set-cloud <cloud>' first")
	}
	cloud, _, err := splitCurrent(cfg.Current)
	if err != nil {
		return fmt.Errorf("config file %s: %w", path, err)
	}

	cfg.Current = fmt.Sprintf("%s/%s", cloud, profile)
	return writeConfig(path, cfg)
}

func writeConfig(path string, cfg *Config) error {
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("creating config directory %s: %w", dir, err)
		}
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("marshaling config: %w", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("writing config file %s: %w", path, err)
	}
	return nil
}
