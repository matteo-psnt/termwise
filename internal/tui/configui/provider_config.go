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

// checkAuth lists the models the provider serves with pc. For keychain auth
// the key tried is typedKey, stored only once the provider accepts it so a
// mistyped one never replaces a key that works. The model cache is skipped:
// it would vouch for a key that has since been revoked.
func checkAuth(ctx context.Context, providerName string, pc config.ProviderConfig, typedKey string) ([]provider.Model, error) {
	key := strings.TrimSpace(typedKey)
	if pc.Auth != "keychain" {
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
	if pc.Auth == "keychain" {
		if err := config.StoreKeychain(providerName, key); err != nil {
			return nil, fmt.Errorf("keychain write: %w", err)
		}
	}
	return models, nil
}
