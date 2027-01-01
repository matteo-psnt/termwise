package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/spf13/cobra"

	"github.com/matteo-psnt/termwise/internal/cliname"
	"github.com/matteo-psnt/termwise/internal/config"
	"github.com/matteo-psnt/termwise/internal/tty"
	"github.com/matteo-psnt/termwise/internal/tui/configui"
)

var configCmd = &cobra.Command{
	Use:           "config",
	Short:         "Manage termwise configuration",
	SilenceUsage:  true,
	SilenceErrors: true,
	PersistentPreRun: func(_ *cobra.Command, _ []string) {
		if cfgPath, err := config.DefaultConfigPath(); err == nil {
			emitConfigWarnings(cfgPath)
		}
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		// Any positional args mean cobra didn't match a subcommand — show help
		// rather than trying to open the TUI with garbage input.
		if len(args) > 0 {
			return cmd.Help()
		}
		if edit, _ := cmd.Flags().GetBool("edit"); edit {
			return editConfig()
		}
		cfgPath, err := config.DefaultConfigPath()
		if err != nil {
			return err
		}
		cfg, exists, err := config.LoadConfig(cfgPath)
		if err != nil {
			// Without a terminal there is no one to work an editor, and
			// starting one would hang a script or CI job: say what is wrong
			// and how to fix it instead.
			if !interactive() {
				return fmt.Errorf("%w\n  %s", err, repairHint())
			}
			// Config exists but failed to parse — open it in $EDITOR so the
			// user can repair it directly. The TUI is recovery, not a dead end.
			fmt.Fprintf(os.Stderr, "Warning: %s\n\nOpening file for repair — fix it and save, or delete it to start fresh.\n\n", err)
			return editConfig()
		}
		return openConfig(cmd.Context(), cfgPath, cfg, exists)
	},
}

// openConfig runs the config screens, or first-time setup when there is no
// config yet, and then the browser sign-in if the user chose it there.
func openConfig(ctx context.Context, cfgPath string, cfg config.FileConfig, exists bool) error {
	err := configui.Open(cfgPath, cfg, exists)
	if errors.Is(err, configui.ErrSignInChatGPT) {
		return loginChatGPT(ctx)
	}
	return err
}

var configUseCmd = &cobra.Command{
	Use:          "use <provider>",
	Short:        "Set the active provider",
	Example:      fmt.Sprintf("  %[1]s config use anthropic\n  %[1]s config use openai", cliname.Name()),
	Args:         cobra.ExactArgs(1),
	SilenceUsage: true,
	RunE: func(_ *cobra.Command, args []string) error {
		return mutateConfig(func(cfg *config.FileConfig) error {
			return config.UseProvider(cfg, args[0])
		})
	},
}

var configRemoveCmd = &cobra.Command{
	Use:          "remove <provider>",
	Short:        "Remove a provider config block",
	Example:      fmt.Sprintf("  %[1]s config remove openai", cliname.Name()),
	Args:         cobra.ExactArgs(1),
	SilenceUsage: true,
	RunE: func(_ *cobra.Command, args []string) error {
		return mutateConfig(func(cfg *config.FileConfig) error {
			return config.RemoveProvider(cfg, args[0])
		})
	},
}

// mutateConfig loads the config, applies fn, and saves atomically. With no
// file it starts from the provider an API key in the environment gives, if
// any, so the new file does not hide it. A parse error is wrapped with a
// recovery hint so the user knows how to fix
// the file before retrying.
func mutateConfig(fn func(*config.FileConfig) error) error {
	cfgPath, err := config.DefaultConfigPath()
	if err != nil {
		return err
	}
	cfg, exists, err := config.LoadConfig(cfgPath)
	if err != nil {
		return fmt.Errorf("%w\n  Config file is invalid — run `%s config --edit` to repair it", err, cliname.Name())
	}
	if !exists {
		cfg, _ = config.ZeroConfigDefaults()
	}
	if err := fn(&cfg); err != nil {
		return err
	}
	return config.SaveConfig(cfgPath, cfg)
}

// mutateActiveProvider is mutateConfig scoped to the currently selected provider.
func mutateActiveProvider(fn func(*config.FileConfig, string) error) error {
	return mutateConfig(func(cfg *config.FileConfig) error {
		name := cfg.SelectedProvider
		if name == "" {
			return fmt.Errorf("no provider selected — run `%s config use <provider>` first", cliname.Name())
		}
		return fn(cfg, name)
	})
}

// interactive reports whether a person is at the terminal to answer a
// prompt or work an editor.
func interactive() bool {
	return tty.IsTerminal(os.Stdin) && tty.IsTerminal(os.Stdout)
}

func repairHint() string {
	return fmt.Sprintf("Run `%s config --edit` to repair it", cliname.Name())
}

// editConfig opens the config file in $EDITOR.
func editConfig() error {
	cfgPath, err := config.DefaultConfigPath()
	if err != nil {
		return err
	}
	if _, err := os.Stat(cfgPath); os.IsNotExist(err) {
		if err := config.SaveConfig(cfgPath, config.FileConfig{}); err != nil {
			return err
		}
	}

	editor := os.Getenv("EDITOR")
	if editor == "" {
		for _, e := range []string{"vim", "nano", "vi"} {
			if _, err := exec.LookPath(e); err == nil {
				editor = e
				break
			}
		}
	}
	if editor == "" {
		return fmt.Errorf("no editor found — set $EDITOR")
	}

	cmd := exec.Command(editor, cfgPath)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("editor exited with error: %w", err)
	}

	// Validate after editing.
	cfg, _, err := config.LoadConfig(cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: %s\n", err)
		return nil
	}
	for _, e := range config.Validate(cfg) {
		fmt.Fprintf(os.Stderr, "Warning: %s\n", e)
	}
	return nil
}

func init() {
	configCmd.Flags().Bool("edit", false, "Open config file in $EDITOR")

	configShowCmd.Flags().Bool("json", false, "Output as JSON")

	configModelCmd.AddCommand(configModelListCmd)
	configModelCmd.AddCommand(configModelSetCmd)

	configAuthCmd.AddCommand(configAuthEnvCmd)
	configAuthCmd.AddCommand(configAuthShellCmd)
	configAuthCmd.AddCommand(configAuthKeychainCmd)

	configCmd.AddCommand(configShowCmd)
	configCmd.AddCommand(configUseCmd)
	configCmd.AddCommand(configModelCmd)
	configCmd.AddCommand(configAuthCmd)
	configCmd.AddCommand(configTestCmd)
	configCmd.AddCommand(configDoctorCmd)
	configCmd.AddCommand(configRemoveCmd)
}
