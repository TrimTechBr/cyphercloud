package config

import "fmt"

// loadConfigFiles loads the local and global config files, in precedence order, skipping any
// path that is empty. Load already treats a missing file as "no error, zero-value Config", so
// any error it returns here means a file that exists failed to be read or parsed — that's
// propagated to the caller rather than swallowed, since silently treating a broken file the
// same as an absent one would silently disable whatever SubscriptionFilter it was meant to
// declare.
func loadConfigFiles(localPath, globalPath string) ([]*Config, error) {
	var cfgs []*Config
	for _, path := range []string{localPath, globalPath} {
		if path == "" {
			continue
		}
		cfg, err := Load(path)
		if err != nil {
			return nil, err
		}
		cfgs = append(cfgs, cfg)
	}
	return cfgs, nil
}

// defaultProfileFor returns the DefaultProfile declared for cloud by the local config file, or
// the global one if the local file doesn't declare that cloud, or the literal "default" if
// neither does.
func defaultProfileFor(cloud, localPath, globalPath string) (string, error) {
	cfgs, err := loadConfigFiles(localPath, globalPath)
	if err != nil {
		return "", err
	}
	for _, cfg := range cfgs {
		if cc, ok := cfg.Clouds[cloud]; ok && cc.DefaultProfile != "" {
			return cc.DefaultProfile, nil
		}
	}
	return defaultProfileName, nil
}

// ResolveProfileConfig looks up the ProfileConfig for a resolved Selection, checking the local
// config file first, then the global one. A cloud/profile combination declared in neither file
// is not an error — it simply means "no filter configured", so the zero-value ProfileConfig is
// returned — UNLESS sel.ProfileExplicit is true, meaning Profile came from an explicit
// --profile flag, CYPHERCLOUD_PROFILE env var, or a config file's `current:` field: a profile
// named on purpose that matches nothing anywhere is very likely a typo, so that case returns an
// error naming the profile and cloud instead of silently applying no filter.
func ResolveProfileConfig(sel Selection, localPath, globalPath string) (ProfileConfig, error) {
	cfgs, err := loadConfigFiles(localPath, globalPath)
	if err != nil {
		return ProfileConfig{}, err
	}

	for _, cfg := range cfgs {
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
