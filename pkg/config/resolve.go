package config

import (
	"fmt"
	"os"
	"strings"
)

// Selection is the resolved {cloud, profile} for a CLI invocation.
type Selection struct {
	Cloud   string
	Profile string
	// ProfileExplicit is true when Profile came from an explicit --profile flag or
	// CYPHERCLOUD_PROFILE env var, as opposed to being defaulted (from CloudConfig.DefaultProfile
	// or the literal "default"). ResolveProfileConfig uses this to tell a likely typo (an
	// explicit profile matching nothing declared anywhere) from an ordinary unconfigured default.
	ProfileExplicit bool
}

// ResolveOptions carries the raw inputs Resolve considers, highest precedence first.
type ResolveOptions struct {
	CloudFlag   string              // --cloud, empty if not passed
	ProfileFlag string              // --profile, empty if not passed
	Getenv      func(string) string // injected for testability; nil means use os.Getenv
	LocalPath   string              // ./.cyphercloud/config
	GlobalPath  string              // ~/.cyphercloud/config
}

const defaultProfileName = "default"

// Resolve determines which cloud and profile a CLI invocation should use, following the
// precedence: --cloud/--profile flags, then CYPHERCLOUD_CLOUD/CYPHERCLOUD_PROFILE env vars,
// then the local config file's `current`, then the global config file's `current`. If a cloud
// is selected via flag or env var without an explicit profile, the profile defaults to that
// cloud's CloudConfig.DefaultProfile — checking the local config file first, then the global
// one — falling back to the literal "default" if no config file declares one. This lookup does
// not change which cloud wins; flag/env still beats a file's `current` outright.
func Resolve(opts ResolveOptions) (Selection, error) {
	getenv := opts.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}

	if opts.CloudFlag != "" {
		if opts.ProfileFlag != "" {
			return Selection{Cloud: opts.CloudFlag, Profile: opts.ProfileFlag, ProfileExplicit: true}, nil
		}
		profile, err := defaultProfileFor(opts.CloudFlag, opts.LocalPath, opts.GlobalPath)
		if err != nil {
			return Selection{}, err
		}
		return Selection{Cloud: opts.CloudFlag, Profile: profile}, nil
	}

	if envCloud := getenv("CYPHERCLOUD_CLOUD"); envCloud != "" {
		if envProfile := getenv("CYPHERCLOUD_PROFILE"); envProfile != "" {
			return Selection{Cloud: envCloud, Profile: envProfile, ProfileExplicit: true}, nil
		}
		profile, err := defaultProfileFor(envCloud, opts.LocalPath, opts.GlobalPath)
		if err != nil {
			return Selection{}, err
		}
		return Selection{Cloud: envCloud, Profile: profile}, nil
	}

	if sel, ok, err := resolveFromFile(opts.LocalPath); err != nil {
		return Selection{}, err
	} else if ok {
		return sel, nil
	}

	if sel, ok, err := resolveFromFile(opts.GlobalPath); err != nil {
		return Selection{}, err
	} else if ok {
		return sel, nil
	}

	return Selection{}, fmt.Errorf("no cloud configured — use --cloud or run 'cyphercloud config set-cloud <cloud>'")
}

func resolveFromFile(path string) (Selection, bool, error) {
	if path == "" {
		return Selection{}, false, nil
	}

	cfg, err := Load(path)
	if err != nil {
		return Selection{}, false, err
	}

	if cfg.Current == "" {
		return Selection{}, false, nil
	}

	cloud, profile, err := splitCurrent(cfg.Current)
	if err != nil {
		return Selection{}, false, fmt.Errorf("config file %s: %w", path, err)
	}

	// A profile named by a config file's `current:` field was chosen on purpose by whoever
	// wrote that file, just like an explicit --profile flag — so it gets the same typo
	// protection in ResolveProfileConfig.
	return Selection{Cloud: cloud, Profile: profile, ProfileExplicit: true}, true, nil
}

func splitCurrent(current string) (cloud, profile string, err error) {
	parts := strings.SplitN(current, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("invalid 'current' value %q, expected format 'cloud/profile'", current)
	}
	return parts[0], parts[1], nil
}
