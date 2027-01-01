package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/matteo-psnt/termwise/internal/cliname"
	"github.com/matteo-psnt/termwise/internal/config"
)

var configAuthCmd = &cobra.Command{
	Use:          "auth",
	Short:        "Configure authentication for the selected provider",
	SilenceUsage: true,
}

var configAuthEnvCmd = &cobra.Command{
	Use:          "env <ENV_VAR>",
	Short:        "Use an environment variable for auth",
	Example:      fmt.Sprintf("  %[1]s config auth env ANTHROPIC_API_KEY", cliname.Name()),
	Args:         cobra.ExactArgs(1),
	SilenceUsage: true,
	RunE: func(_ *cobra.Command, args []string) error {
		return mutateActiveProvider(func(cfg *config.FileConfig, name string) error {
			return config.SetAuthEnv(cfg, name, args[0])
		})
	},
}

var configAuthShellCmd = &cobra.Command{
	Use:          "cmd <COMMAND>",
	Short:        "Use a shell command to retrieve the API key",
	Example:      fmt.Sprintf("  %[1]s config auth cmd \"op read 'op://personal/openai/api-key'\"", cliname.Name()),
	Args:         cobra.ExactArgs(1),
	SilenceUsage: true,
	RunE: func(_ *cobra.Command, args []string) error {
		return mutateActiveProvider(func(cfg *config.FileConfig, name string) error {
			return config.SetAuthCmd(cfg, name, args[0])
		})
	},
}

var configAuthKeychainCmd = &cobra.Command{
	Use:          "keychain <ENTRY>",
	Short:        "Use a system keychain entry for auth",
	Example:      fmt.Sprintf("  %[1]s config auth keychain termwise-anthropic", cliname.Name()),
	Args:         cobra.ExactArgs(1),
	SilenceUsage: true,
	RunE: func(_ *cobra.Command, args []string) error {
		return mutateActiveProvider(func(cfg *config.FileConfig, name string) error {
			return config.SetAuthKeychain(cfg, name, args[0])
		})
	},
}
