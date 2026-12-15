package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/matteo-psnt/termwise/internal/auth"
	"github.com/matteo-psnt/termwise/internal/catalog"
	"github.com/matteo-psnt/termwise/internal/cliname"
	"github.com/matteo-psnt/termwise/internal/config"
)

var loginCmd = &cobra.Command{
	Use:   "login <provider>",
	Short: "Sign in to a provider in the browser",
	Long: `Sign in to a provider in the browser instead of pasting an API key.

Supported: openrouter. The key OpenRouter issues is stored in the macOS
Keychain and the provider is set to read it from there.`,
	Example:       fmt.Sprintf("  %s login openrouter", cliname.Name()),
	Args:          cobra.ExactArgs(1),
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if args[0] != "openrouter" {
			return fmt.Errorf("browser login is only available for openrouter, not %q", args[0])
		}
		return loginOpenRouter(cmd.Context())
	},
}

func loginOpenRouter(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	key, err := auth.OpenRouter{
		Open: openBrowser,
		ShowURL: func(u string) {
			fmt.Fprintf(os.Stderr, "Opening OpenRouter in your browser. If it does not open, visit:\n\n  %s\n\nWaiting for you to finish there...\n", u)
		},
	}.Login(ctx)
	if err != nil {
		return err
	}
	if err := config.StoreKeychain("openrouter", key); err != nil {
		return fmt.Errorf("saving the key to the keychain: %w", err)
	}

	cfgPath, err := config.DefaultConfigPath()
	if err != nil {
		return err
	}
	cfg, _, err := config.LoadConfig(cfgPath)
	if err != nil {
		return err
	}
	if err := config.SetAuthKeychain(&cfg, "openrouter", config.DefaultKeychainEntry("openrouter")); err != nil {
		return err
	}
	if pc := cfg.Providers["openrouter"]; pc.Model == "" {
		pc.Model = catalog.DefaultModel("openrouter")
		config.SetProvider(&cfg, "openrouter", pc)
	}
	if err := config.SaveConfig(cfgPath, cfg); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "Signed in to OpenRouter. Use it with `%s config use openrouter`.\n", cliname.Name())
	return nil
}

func openBrowser(url string) error {
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	return exec.Command(name, url).Start() //nolint:gosec,noctx // Launches the user's browser on a URL we built.
}
