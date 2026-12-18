package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A misspelled or unsupported effort must never reach the API: the model's
// own levels decide, and anything else means the default.
func TestEffectiveEffortOnlySendsLevelsTheModelAccepts(t *testing.T) {
	for _, tc := range []struct {
		provider, model, configured, want string
	}{
		{"anthropic", "claude-haiku-5-5", "high", "high"},
		{"anthropic", "claude-haiku-5-5", "max", "max"},
		{"anthropic", "claude-haiku-5-5", "", DefaultEffort},
		{"anthropic", "claude-haiku-5-5", "hgih", DefaultEffort},
		{"anthropic", "claude-haiku-5-5", "HIGH", DefaultEffort},
		{"openai", "gpt-5.5", "max", DefaultEffort}, // gpt-5.5 tops out at xhigh
		{"openai", "gpt-5.5", "xhigh", "xhigh"},
		{"anthropic", "no-such-model", "high", ""},
	} {
		if got := EffectiveEffort(tc.provider, tc.model, tc.configured); got != tc.want {
			t.Errorf("EffectiveEffort(%s, %s, %q) = %q, want %q", tc.provider, tc.model, tc.configured, got, tc.want)
		}
	}
}

func TestStartupWarnsAboutAnUnknownEffort(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	cfg := "selected_provider = \"anthropic\"\n\n[providers.anthropic]\nmodel = \"claude-haiku-5-5\"\neffort = \"hgih\"\n\n[providers.openai]\neffort = \"xhigh\"\n"
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	warnings := CheckConfigWarnings(path)
	if len(warnings) != 1 || !strings.Contains(warnings[0], `"hgih"`) || !strings.Contains(warnings[0], "providers.anthropic.effort") {
		t.Errorf("warnings = %q, want one about providers.anthropic.effort", warnings)
	}
}
