package main

import (
	"github.com/TrimTechBr/cyphercloud/pkg/config"
	"github.com/spf13/cobra"
)

// globalConfigPathFunc is a seam for testing — overridden in tests to point at a temp file
// instead of the real ~/.cyphercloud/config.
var globalConfigPathFunc = config.GlobalConfigPath

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage CypherCloud configuration",
}

var configSetCloudCmd = &cobra.Command{
	Use:   "set-cloud <cloud>",
	Short: "Set the default cloud (and optionally profile) in the global config file",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		// Deliberately named --default-profile, not --profile: rootCmd already
		// registers a persistent --profile flag (Task 4) meaning "which profile
		// to use for this invocation" — a local flag on this subcommand named
		// --profile would shadow it (cobra allows this) but mean something
		// different here ("which profile to pair with the cloud being set"),
		// which is confusing even though it would technically work.
		profile, _ := cmd.Flags().GetString("default-profile")
		path, err := globalConfigPathFunc()
		if err != nil {
			return err
		}
		if err := config.SetCurrent(path, args[0], profile); err != nil {
			return err
		}
		cmd.Printf("Set current cloud to %q\n", args[0])
		return nil
	},
}

var configSetProfileCmd = &cobra.Command{
	Use:   "set-profile <profile>",
	Short: "Set the default profile for the currently configured cloud",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		path, err := globalConfigPathFunc()
		if err != nil {
			return err
		}
		if err := config.SetProfile(path, args[0]); err != nil {
			return err
		}
		cmd.Printf("Set current profile to %q\n", args[0])
		return nil
	},
}

func init() {
	rootCmd.AddCommand(configCmd)
	configCmd.AddCommand(configSetCloudCmd)
	configCmd.AddCommand(configSetProfileCmd)
	configSetCloudCmd.Flags().String("default-profile", "", "Profile to pair with the cloud (defaults to the cloud's configured default, or \"default\")")
}
