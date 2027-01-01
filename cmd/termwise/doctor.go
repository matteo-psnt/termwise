package main

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/matteo-psnt/termwise/internal/cliname"
	"github.com/matteo-psnt/termwise/internal/config"
	"github.com/matteo-psnt/termwise/internal/provider"
)

// runDoctor prints a per-check diagnostic report and returns true if all pass.
func runDoctor(cfgPath string) bool {
	allOk := true
	pass := func(msg string) { fmt.Printf("  ✓ %s\n", msg) }
	warn := func(msg string) { fmt.Printf("  ! %s\n", msg) }
	fail := func(msg string) { fmt.Printf("  ✗ %s\n", msg); allOk = false }

	fmt.Printf("Config: %s\n\n", cfgPath)

	cfg, exists, err := config.LoadEffective(cfgPath)
	switch {
	case err != nil:
		fail("File: " + err.Error())
		if exists {
			fmt.Printf("    → Run `%s config --edit` to repair\n", cliname.Name())
		}
		return false
	case exists:
		pass("File: exists and valid TOML")
	default:
		pass("File: none, using the API key in the environment")
	}

	// selected_provider set and known.
	if cfg.SelectedProvider == "" {
		fail("selected_provider: not set")
		fmt.Printf("    → Run `%s config use <provider>`\n", cliname.Name())
		return false
	}
	knownNames := config.ProviderNames()
	known := slices.Contains(knownNames, cfg.SelectedProvider)
	if known {
		pass("selected_provider: " + cfg.SelectedProvider)
	} else {
		fail("selected_provider: " + cfg.SelectedProvider + " (not a known provider)")
		fmt.Printf("    → Supported: %s\n", strings.Join(knownNames, ", "))
	}

	// Provider block.
	pc, hasBlock := cfg.Providers[cfg.SelectedProvider]
	if !hasBlock {
		fail("[providers." + cfg.SelectedProvider + "]: no config block")
		fmt.Printf("    → Run `%s config` to configure it\n", cliname.Name())
		return allOk
	}
	pass("[providers." + cfg.SelectedProvider + "]: block found")

	// Model.
	if pc.Model != "" {
		pass("Model: " + pc.Model)
	} else {
		fail("Model: not set")
		fmt.Printf("    → Run `%s config model set <model>`\n", cliname.Name())
	}

	// Auth credentials, then whether the provider accepts them.
	auth, authErr := config.ResolveAuth(cfg.SelectedProvider, pc)
	authDesc := authSummary(cfg.SelectedProvider, pc)
	switch {
	case authErr != nil:
		fail("Auth: " + authDesc + " — " + authErr.Error())
	case auth.Fallback != nil:
		warn("Auth: " + authDesc + " — " + auth.Fallback.String())
	case provider.HasNoAuth(cfg.SelectedProvider):
		pass("Auth: not required")
	default:
		pass("Auth: " + authDesc + " — key resolved")
	}
	if known && authErr == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := config.FetchProviderModels(ctx, cfg.SelectedProvider, pc.Model, auth); err != nil {
			fail("Connection: " + provider.Explain(cfg.SelectedProvider, pc.Model, err).Error())
		} else {
			pass("Connection: " + cfg.SelectedProvider + " answered")
		}
	}

	// Settings — validated through the central registry so each SettingDef owns its rules.
	for _, def := range config.Settings {
		val := def.Get(cfg)
		display := def.Resolve(cfg)
		label := def.Label
		if def.Validate != nil {
			if err := def.Validate(val); err != nil {
				fail(label + ": " + err.Error())
				continue
			}
		}
		if val == "" {
			pass(label + ": " + display + " (default)")
		} else {
			pass(label + ": " + display)
		}
	}

	fmt.Println()
	if allOk {
		fmt.Println("All checks passed.")
	}
	return allOk
}

var configDoctorCmd = &cobra.Command{
	Use:          "doctor",
	Short:        "Check the configuration and the connection",
	SilenceUsage: true,
	RunE: func(_ *cobra.Command, _ []string) error {
		cfgPath, err := config.DefaultConfigPath()
		if err != nil {
			return err
		}
		if !runDoctor(cfgPath) {
			os.Exit(1)
		}
		return nil
	},
}
