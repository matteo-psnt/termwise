package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/matteo-psnt/termwise/internal/cliname"
	"github.com/matteo-psnt/termwise/internal/config"
	"github.com/matteo-psnt/termwise/internal/provider"
	"github.com/matteo-psnt/termwise/internal/tty"
)

var configTestCmd = &cobra.Command{
	Use:          "test",
	Short:        "Test connectivity for the selected provider",
	SilenceUsage: true,
	RunE: func(_ *cobra.Command, _ []string) error {
		cfgPath, err := config.DefaultConfigPath()
		if err != nil {
			return err
		}
		cfg, _, err := config.LoadEffective(cfgPath)
		if err != nil {
			return err
		}
		name := cfg.SelectedProvider
		if name == "" {
			return fmt.Errorf("no provider selected — run `%s config use <provider>`", cliname.Name())
		}
		pc, ok := cfg.Providers[name]
		if !ok {
			return fmt.Errorf("provider %q has no config block — run `%s config` to set it up", name, cliname.Name())
		}

		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		clearStatus := showStatus("Testing " + name + "...")
		_, auth, err := fetchModels(ctx, name, pc)
		clearStatus()
		if auth.Fallback != nil {
			fmt.Fprintf(os.Stderr, "%s: warning: %s\n", cliname.Name(), auth.Fallback)
		}
		if err != nil {
			return fmt.Errorf("connection failed: %w", err)
		}
		fmt.Printf("✓ %s is reachable\n", name)
		return nil
	},
}

// showStatus shows msg on stderr until the returned func clears it. Anywhere
// but a terminal it does nothing: a log would keep the message and raw escape
// codes.
func showStatus(msg string) (clearStatus func()) {
	if !tty.IsTerminal(os.Stderr) {
		return func() {}
	}
	fmt.Fprint(os.Stderr, msg)
	return func() { fmt.Fprint(os.Stderr, "\r\033[K") }
}

// fetchModels asks the provider for its models, and returns the auth it used.
func fetchModels(ctx context.Context, name string, pc config.ProviderConfig) ([]provider.Model, config.ResolvedAuth, error) {
	auth, err := config.ResolveAuth(name, pc)
	if err != nil {
		return nil, auth, err
	}
	models, err := config.FetchProviderModels(ctx, name, pc.Model, auth)
	return models, auth, provider.Explain(name, pc.Model, err)
}
