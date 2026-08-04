package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// SetCurrent loads the config at path (a missing file starts fresh, matching Load's own
// behavior), sets Current to "<cloud>/<profile>", ensures Clouds[cloud] and
// Clouds[cloud].Profiles[profile] both exist, and writes the result back to path (creating parent
// directories as needed). An empty profile resolves via Clouds[cloud].DefaultProfile if the file
// already declares one, else the literal "default". The Profiles entry must exist because
// resolveFromFile marks any profile sourced from current: as explicit, and ResolveProfileConfig
// errors on an explicit profile that matches nothing -- so writing current: without a matching
// Profiles entry would make every subsequent command fail.
func SetCurrent(path, cloud, profile string) error {
	cfg, err := Load(path)
	if err != nil {
		return err
	}

	if profile == "" {
		if cc, ok := cfg.Clouds[cloud]; ok && cc.DefaultProfile != "" {
			profile = cc.DefaultProfile
		} else {
			profile = defaultProfileName
		}
	}

	cfg.Current = fmt.Sprintf("%s/%s", cloud, profile)
	ensureProfile(cfg, cloud, profile)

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
	ensureProfile(cfg, cloud, profile)

	return writeConfig(path, cfg)
}

// ensureProfile makes sure cfg.Clouds[cloud].Profiles[profile] exists (as a zero-value
// ProfileConfig if not already present), creating any missing maps along the way -- including
// cfg.Clouds itself, which is nil whenever a hand-written or freshly-loaded config file has no
// clouds: key at all. Both SetCurrent and SetProfile call this right before writing, since
// resolveFromFile treats any profile named by current: as explicit -- see SetCurrent's doc
// comment.
func ensureProfile(cfg *Config, cloud, profile string) {
	if cfg.Clouds == nil {
		cfg.Clouds = make(map[string]CloudConfig)
	}
	cc := cfg.Clouds[cloud]
	if cc.Profiles == nil {
		cc.Profiles = make(map[string]ProfileConfig)
	}
	if _, ok := cc.Profiles[profile]; !ok {
		cc.Profiles[profile] = ProfileConfig{}
	}
	cfg.Clouds[cloud] = cc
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
