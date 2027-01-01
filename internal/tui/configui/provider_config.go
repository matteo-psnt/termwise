package configui

import (
	"context"
	"fmt"
	"strings"

	"github.com/matteo-psnt/termwise/internal/config"
	"github.com/matteo-psnt/termwise/internal/provider"
)

const defaultOllamaBaseURL = "http://localhost:11434"

// buildProviderConfigFromAuthInput returns pc with its auth replaced by what
// was typed in; everything else in pc is kept.
func buildProviderConfigFromAuthInput(pc config.ProviderConfig, providerName, method, inputVal, fallback string) config.ProviderConfig {
	val := strings.TrimSpace(inputVal)
	if val == "" {
		val = fallback
	}

	pc.Auth, pc.EnvVar, pc.APIKeyCmd, pc.KeychainEntry = method, "", "", ""
	switch {
	case provider.HasNoAuth(providerName):
		pc.Auth = "env"
		pc.BaseURL = ""
		if val != defaultOllamaBaseURL {
			pc.BaseURL = val
		}
	case method == "env":
		pc.EnvVar = val
	case method == "cmd":
		pc.APIKeyCmd = val
	case method == "keychain":
		// val is the key itself, which must never reach the config file.
		pc.KeychainEntry = config.DefaultKeychainEntry(providerName)
	}

	return pc
}

// typedKey is the API key in a keychain field's value, or "" for the other
// auth methods.
func typedKey(method, inputVal string) string {
	if method != "keychain" {
		return ""
	}
	return strings.TrimSpace(inputVal)
}

// checkAuth lists the models the provider serves with pc, using newKey, one
// not in the keychain yet, when there is one. The model cache is skipped: it
// would vouch for a key that has since been revoked.
func checkAuth(ctx context.Context, providerName string, pc config.ProviderConfig, newKey string) ([]provider.Model, error) {
	key := newKey
	if key == "" {
		auth, err := config.ResolveAuth(providerName, pc)
		if err != nil {
			return nil, err
		}
		key = auth.APIKey
	}

	models, err := provider.ListModels(ctx, providerName, provider.Config{APIKey: key, Model: pc.Model, BaseURL: pc.BaseURL})
	if err != nil {
		return nil, err
	}
	if len(models) == 0 {
		return nil, fmt.Errorf("no models returned by %s", providerName)
	}
	return models, nil
}

// listModels is the editor's model list: cached, unless newKey is set.
func listModels(ctx context.Context, providerName string, pc config.ProviderConfig, newKey string) ([]provider.Model, error) {
	if newKey != "" {
		return checkAuth(ctx, providerName, pc, newKey)
	}
	return config.ListProviderModels(ctx, providerName, pc)
}

// save writes the config and newKeys, the accepted API keys by provider.
// Keys go first, so a saved config never names a key that was not stored.
func save(cfgPath string, cfg config.FileConfig, newKeys map[string]string) error {
	for providerName, key := range newKeys {
		if key == "" {
			continue
		}
		if err := config.StoreKeychain(providerName, key); err != nil {
			return fmt.Errorf("keychain write: %w", err)
		}
	}
	return config.SaveConfig(cfgPath, cfg)
}
