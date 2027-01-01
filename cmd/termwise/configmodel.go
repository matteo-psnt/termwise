package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/matteo-psnt/termwise/internal/cliname"
	"github.com/matteo-psnt/termwise/internal/config"
)

var configModelCmd = &cobra.Command{
	Use:          "model",
	Short:        "Manage models",
	SilenceUsage: true,
}

var configModelListCmd = &cobra.Command{
	Use:          "list [provider]",
	Short:        "List available models for the selected (or given) provider",
	Args:         cobra.MaximumNArgs(1),
	SilenceUsage: true,
	RunE: func(_ *cobra.Command, args []string) error {
		cfgPath, err := config.DefaultConfigPath()
		if err != nil {
			return err
		}
		cfg, _, err := config.LoadEffective(cfgPath)
		if err != nil {
			return err
		}

		name := cfg.SelectedProvider
		if len(args) == 1 {
			name = args[0]
		}
		if name == "" {
			return fmt.Errorf("no provider selected — pass a provider name or run `%s config use <provider>`", cliname.Name())
		}

		pc, ok := cfg.Providers[name]
		if !ok {
			return fmt.Errorf("provider %q is not configured — run `%s config` to set it up", name, cliname.Name())
		}

		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		clearStatus := showStatus("Fetching models for " + name + "...")
		models, err := config.ListProviderModels(ctx, name, pc)
		clearStatus()
		if err != nil {
			return fmt.Errorf("listing models: %w", err)
		}
		for _, m := range models {
			fmt.Println(m.ID)
		}
		return nil
	},
}

var configModelSetCmd = &cobra.Command{
	Use:          "set <model>",
	Short:        "Set the model for the selected provider",
	Example:      fmt.Sprintf("  %[1]s config model set claude-sonnet-4-6\n  %[1]s config model set gpt-4o", cliname.Name()),
	Args:         cobra.ExactArgs(1),
	SilenceUsage: true,
	RunE: func(_ *cobra.Command, args []string) error {
		modelID := args[0]
		return mutateActiveProvider(func(cfg *config.FileConfig, name string) error {
			if err := config.SetModel(cfg, name, modelID); err != nil {
				return err
			}
			// Validate the model against the API, but don't fail the save on error.
			pc := cfg.Providers[name]
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()

			clearStatus := showStatus("Validating model...")
			models, _, err := fetchModels(ctx, name, pc)
			clearStatus()
			if err != nil {
				fmt.Fprintf(os.Stderr, "Warning: could not validate model for %s — saved anyway\n", name)
				return nil
			}
			for _, m := range models {
				if m.ID == modelID {
					return nil
				}
			}
			return fmt.Errorf("model %q not found for provider %q", modelID, name)
		})
	},
}
