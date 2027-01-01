package configui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/fantasy"
	"github.com/zalando/go-keyring"

	"github.com/matteo-psnt/termwise/internal/config"
	"github.com/matteo-psnt/termwise/internal/provider"
)

// fakeList answers the "fake" provider's model list requests.
var fakeList func(provider.Config) ([]provider.Model, error)

func init() {
	provider.Register(provider.Info{
		Name: "fake", DisplayName: "Fake", DefaultEnvVar: "FAKE_API_KEY",
		NewModel:   func(provider.Config) (fantasy.LanguageModel, error) { return nil, errors.New("unused") },
		ListModels: func(_ context.Context, c provider.Config) ([]provider.Model, error) { return fakeList(c) },
	})
}

// useFakeProvider keeps a test off the real keychain, config and network, and
// has the fake provider accept only goodKey. It returns the last request.
func useFakeProvider(t *testing.T, goodKey string) *provider.Config {
	t.Helper()
	keyring.MockInit()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("FAKE_API_KEY", "")
	var last provider.Config
	fakeList = func(c provider.Config) ([]provider.Model, error) {
		last = c
		if c.APIKey != goodKey {
			return nil, errors.New("invalid API key")
		}
		return []provider.Model{{ID: "m"}}, nil
	}
	return &last
}

func storedKey(t *testing.T) string {
	t.Helper()
	key, err := keyring.Get("termwise", config.DefaultKeychainEntry("fake"))
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// fakeAuthEditor opens the auth editor on method's value field.
func fakeAuthEditor(pc config.ProviderConfig, method, typed string) authEditorModel {
	m := newAuthEditor("fake", pc, newStylesForTheme(true, ""))
	m.method = method
	m.setupInput()
	m.input.SetValue(typed)
	m.step = authStepEnterValue
	return m
}

func fakeWizard(method, typed string) wizardModel {
	m := newWizardModel(true, "default")
	m.provider, m.authMethod, m.keyMethod = "fake", method, method
	m.setupEnterValue()
	m.input.SetValue(typed)
	m.step = wizEnterValue
	return m
}

func TestKeyIsStoredOnlyOnceAccepted(t *testing.T) {
	screens := map[string]func(key string) error{
		"auth editor": func(key string) error {
			return fakeAuthEditor(config.ProviderConfig{}, "keychain", key).verifyCmd()().(editorAuthMsg).err
		},
		"wizard": func(key string) error {
			return fakeWizard("keychain", key).fetchModelsCmd()().(wizModelsMsg).err
		},
	}
	for name, check := range screens {
		t.Run(name, func(t *testing.T) {
			useFakeProvider(t, "new")
			if err := config.StoreKeychain("fake", "old"); err != nil {
				t.Fatal(err)
			}
			if err := check("typo"); err == nil {
				t.Fatal("the rejected key passed")
			}
			if got := storedKey(t); got != "old" {
				t.Fatalf("stored key = %q after a rejected one, want the old key", got)
			}
			// Pasted keys often end in a newline, which the field turns into a space.
			if err := check(" new "); err != nil {
				t.Fatal(err)
			}
			if got := storedKey(t); got != "new" {
				t.Errorf("stored key = %q, want the accepted one", got)
			}
		})
	}
}

// A key accepted earlier may since have been revoked, so the cached model
// list must not vouch for it.
func TestAuthCheckSkipsTheModelCache(t *testing.T) {
	useFakeProvider(t, "k")
	t.Setenv("FAKE_API_KEY", "k")
	if _, err := config.ListProviderModels(t.Context(), "fake", config.ProviderConfig{}); err != nil {
		t.Fatal(err)
	}
	fakeList = func(provider.Config) ([]provider.Model, error) { return nil, errors.New("revoked") }
	if msg := fakeWizard("env", "").fetchModelsCmd()().(wizModelsMsg); msg.err == nil {
		t.Error("wizard: the revoked key passed")
	}
	if msg := fakeAuthEditor(config.ProviderConfig{}, "env", "").verifyCmd()().(editorAuthMsg); msg.ok {
		t.Error("auth editor: the revoked key passed")
	}
}

func TestAuthEditKeepsTheRestOfTheProvider(t *testing.T) {
	last := useFakeProvider(t, "k")
	pc := config.ProviderConfig{Auth: "env", EnvVar: "K", Model: "m", Effort: "high", BaseURL: "https://proxy.example"}
	m := newEditorModel("", config.FileConfig{SelectedProvider: "fake", Providers: map[string]config.ProviderConfig{"fake": pc}}, true)
	ae := fakeAuthEditor(pc, "cmd", "echo k")
	ae.step = authStepVerify
	m.authEditor = &ae

	got, _ := m.Update(ae.verifyCmd()())
	if last.BaseURL != pc.BaseURL {
		t.Errorf("checked against base URL %q, want %q", last.BaseURL, pc.BaseURL)
	}
	want := config.ProviderConfig{Auth: "cmd", APIKeyCmd: "echo k", Model: "m", Effort: "high", BaseURL: pc.BaseURL}
	if saved := got.(editorModel).cfg.Providers["fake"]; saved != want {
		t.Errorf("saved %+v, want %+v", saved, want)
	}
}

// Picking the method in use is the only way to change its variable or
// command, or to replace the key.
func TestCurrentAuthMethodOpensItsValue(t *testing.T) {
	useFakeProvider(t, "k")
	t.Setenv("FAKE_API_KEY", "k")
	longCmd := "echo " + strings.Repeat("x", 300)
	tests := []struct {
		pc   config.ProviderConfig
		want string
	}{
		{config.ProviderConfig{}, ""},
		{config.ProviderConfig{Auth: "env", EnvVar: "MY_KEY"}, "MY_KEY"},
		{config.ProviderConfig{Auth: "cmd", APIKeyCmd: longCmd}, longCmd},
		{config.ProviderConfig{Auth: "keychain", KeychainEntry: "termwise-fake"}, ""},
	}
	for _, tt := range tests {
		m := newAuthEditor("fake", tt.pc, newStylesForTheme(true, ""))
		m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if m.step != authStepEnterValue || m.input.Value() != tt.want {
			t.Errorf("auth %q: step = %v, value = %q; want the field holding %q", tt.pc.Auth, m.step, m.input.Value(), tt.want)
		}
	}
}

func TestSwitchingToADetectedVariableSkipsTheField(t *testing.T) {
	useFakeProvider(t, "k")
	t.Setenv("FAKE_API_KEY", "k")
	m := newAuthEditor("fake", config.ProviderConfig{Auth: "keychain"}, newStylesForTheme(true, ""))
	m.methodCursor = 0 // env
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.step != authStepVerify {
		t.Errorf("step = %v, want the check to start", m.step)
	}
}

func TestTypedAuthValuesAreTrimmed(t *testing.T) {
	tests := []struct {
		provider, method, typed, fallback string
		want                              config.ProviderConfig
	}{
		{"fake", "env", " MY_KEY ", "FAKE_API_KEY", config.ProviderConfig{Auth: "env", EnvVar: "MY_KEY"}},
		{"fake", "env", "  ", "FAKE_API_KEY", config.ProviderConfig{Auth: "env", EnvVar: "FAKE_API_KEY"}},
		{"fake", "cmd", " pass show k ", "", config.ProviderConfig{Auth: "cmd", APIKeyCmd: "pass show k"}},
		{"ollama", "env", " http://box:11434 ", defaultOllamaBaseURL, config.ProviderConfig{Auth: "env", BaseURL: "http://box:11434"}},
		{"ollama", "env", " ", defaultOllamaBaseURL, config.ProviderConfig{Auth: "env"}},
	}
	for _, tt := range tests {
		if got := buildProviderConfigFromAuthInput(config.ProviderConfig{}, tt.provider, tt.method, tt.typed, tt.fallback); got != tt.want {
			t.Errorf("%s %s %q: got %+v, want %+v", tt.provider, tt.method, tt.typed, got, tt.want)
		}
	}
}
