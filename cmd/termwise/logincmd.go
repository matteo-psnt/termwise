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
	"github.com/matteo-psnt/termwise/internal/provider"
	"github.com/matteo-psnt/termwise/internal/provider/chatgpt"
)

var loginCmd = &cobra.Command{
	Use:   "login <provider>",
	Short: "Sign in to a provider in the browser",
	Long: `Sign in to a provider in the browser instead of pasting an API key.

Supported:
  openrouter  OpenRouter issues an API key, stored in the macOS Keychain.
  chatgpt     Sign in with ChatGPT: requests count against your ChatGPT
              plan instead of API billing. Tokens are stored in the Keychain.`,
	Example:       fmt.Sprintf("  %[1]s login openrouter\n  %[1]s login chatgpt", cliname.Name()),
	Args:          cobra.ExactArgs(1),
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		switch args[0] {
		case "openrouter":
			return loginOpenRouter(cmd.Context())
		case chatgpt.Name:
			return loginChatGPT(cmd.Context())
		}
		return fmt.Errorf("browser login is available for openrouter and chatgpt, not %q", args[0])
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

var logoutCmd = &cobra.Command{
	Use:           "logout chatgpt",
	Short:         "Sign out of ChatGPT and revoke termwise's access",
	Args:          cobra.ExactArgs(1),
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if args[0] != chatgpt.Name {
			return fmt.Errorf("logout is only needed for chatgpt; other providers use API keys")
		}
		ctx := cmd.Context()
		if ctx == nil {
			ctx = context.Background()
		}
		dir, err := auth.ConfigDir()
		if err != nil {
			return err
		}
		revoked, err := auth.ChatGPT{Dir: dir}.Logout(ctx)
		if err != nil {
			return err
		}
		if revoked {
			fmt.Fprintln(os.Stderr, "Signed out of ChatGPT. termwise's access was revoked.")
		} else {
			fmt.Fprintln(os.Stderr, "Signed out of ChatGPT locally, but OpenAI did not confirm the revocation.\nYou can disconnect termwise in ChatGPT settings.")
		}
		return nil
	},
}

func loginChatGPT(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	dir, err := auth.ConfigDir()
	if err != nil {
		return err
	}
	email, err := auth.ChatGPT{
		Dir:  dir,
		Open: openBrowser,
		ShowURL: func(u string) {
			fmt.Fprintf(os.Stderr, "Opening Sign in with ChatGPT in your browser. If it does not open, visit:\n\n  %s\n\nWaiting for you to finish there...\n", u)
		},
	}.Login(ctx)
	if err != nil {
		return err
	}

	cfgPath, err := config.DefaultConfigPath()
	if err != nil {
		return err
	}
	cfg, _, err := config.LoadConfig(cfgPath)
	if err != nil {
		return err
	}
	pc := cfg.Providers[chatgpt.Name]
	pc.Auth, pc.EnvVar, pc.APIKeyCmd, pc.KeychainEntry = "chatgpt", "", "", ""
	if pc.Model == "" {
		pc.Model = chatGPTDefaultModel(ctx)
	}
	config.SetProvider(&cfg, chatgpt.Name, pc)
	if cfg.SelectedProvider == "" {
		cfg.SelectedProvider = chatgpt.Name
	}
	if err := config.SaveConfig(cfgPath, cfg); err != nil {
		return err
	}
	who := "ChatGPT"
	if email != "" {
		who += " as " + email
	}
	fmt.Fprintf(os.Stderr, "Signed in to %s. Requests will count against your ChatGPT plan.\nUse it with `%s config use chatgpt` (model %s).\n", who, cliname.Name(), pc.Model)
	return nil
}

// chatGPTDefaultModel picks catwalk's default OpenAI model if the account
// offers it, else the account's first model.
func chatGPTDefaultModel(ctx context.Context) string {
	want := catalog.DefaultModel("openai")
	models, err := provider.ListModels(ctx, chatgpt.Name, provider.Config{})
	if err != nil || len(models) == 0 {
		return want
	}
	for _, m := range models {
		if m.ID == want {
			return want
		}
	}
	return models[0].ID
}

func openBrowser(url string) error {
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	return exec.Command(name, url).Start() //nolint:gosec,noctx // Launches the user's browser on a URL we built.
}
