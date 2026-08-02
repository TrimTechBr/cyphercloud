package config

import "fmt"

// loadConfigFiles loads the local and global config files, in precedence order, skipping any
// path that is empty and silently dropping any file that is missing, unreadable, or malformed.
// This lookup sits on top of the authoritative --cloud/--profile/env/`current` precedence in
// Resolve — a bad file here just means "doesn't declare anything", not a new error surface.
func loadConfigFiles(localPath, globalPath string) []*Config {
	var cfgs []*Config
	for _, path := range []string{localPath, globalPath} {
		if path == "" {
			continue
		}
		if cfg, err := Load(path); err == nil {
			cfgs = append(cfgs, cfg)
		}
	}
	return cfgs
}

// defaultProfileFor returns the DefaultProfile declared for cloud by the local config file, or
// the global one if the local file doesn't declare that cloud, or the literal "default" if
// neither does.
func defaultProfileFor(cloud, localPath, globalPath string) string {
	for _, cfg := range loadConfigFiles(localPath, globalPath) {
		if cc, ok := cfg.Clouds[cloud]; ok && cc.DefaultProfile != "" {
			return cc.DefaultProfile
		}
	}
	return defaultProfileName
}

// ResolveProfileConfig looks up the ProfileConfig for a resolved Selection, checking the local
// config file first, then the global one. A cloud/profile combination declared in neither file
// is not an error — it simply means "no filter configured", so the zero-value ProfileConfig is
// returned — UNLESS sel.ProfileExplicit is true, meaning Profile came from an explicit
// --profile flag or CYPHERCLOUD_PROFILE env var: a profile the user typed by hand that matches
// nothing anywhere is very likely a typo, so that case returns an error naming the profile and
// cloud instead of silently applying no filter.
func ResolveProfileConfig(sel Selection, localPath, globalPath string) (ProfileConfig, error) {
	for _, cfg := range loadConfigFiles(localPath, globalPath) {
		if cc, ok := cfg.Clouds[sel.Cloud]; ok {
			if pc, ok := cc.Profiles[sel.Profile]; ok {
				return pc, nil
			}
		}
	}

	if sel.ProfileExplicit {
		return ProfileConfig{}, fmt.Errorf("profile %q not found for cloud %q in any config file", sel.Profile, sel.Cloud)
	}
	return ProfileConfig{}, nil
}
