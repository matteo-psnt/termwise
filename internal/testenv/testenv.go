// Package testenv keeps tests off the user's real setup: their home directory,
// API keys, keychain and providers.
package testenv

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"charm.land/fantasy"
	"github.com/zalando/go-keyring"

	"github.com/matteo-psnt/termwise/internal/provider"
)

// Isolate points HOME at a temp dir, replaces the keychain with an empty one,
// and clears provider keys from the environment along with what would lead to
// the real shell startup files. It returns where the config file would live.
func Isolate(t *testing.T) string {
	t.Helper()
	keyring.MockInit()
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, key := range []string{"ZDOTDIR", "XDG_CONFIG_HOME", "SHELL"} {
		t.Setenv(key, "")
	}
	for _, p := range provider.Catalog() {
		if p.DefaultEnvVar != "" {
			t.Setenv(p.DefaultEnvVar, "")
		}
	}
	return filepath.Join(home, ".config", "termwise", "config.toml")
}

// FakeModels answers the "fake" provider's model list requests; tests set it.
var FakeModels func(provider.Config) ([]provider.Model, error)

func init() {
	provider.Register(provider.Info{
		Name: "fake", DisplayName: "Fake", DefaultEnvVar: "FAKE_API_KEY",
		NewModel:   func(provider.Config) (fantasy.LanguageModel, error) { return nil, errors.New("no model") },
		ListModels: func(_ context.Context, c provider.Config) ([]provider.Model, error) { return FakeModels(c) },
	})
}
