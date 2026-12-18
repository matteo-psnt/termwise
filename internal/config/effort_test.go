package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/matteo-psnt/termwise/internal/catalog"
)

// A misspelled or unsupported effort must never reach the API: the model's
// own levels decide, and anything else means the default. Expectations come
// from the catalog itself, which may be the embedded snapshot or a newer
// cached copy.
func TestEffectiveEffortOnlySendsLevelsTheModelAccepts(t *testing.T) {
	checked := 0
	for _, p := range []string{"anthropic", "openai"} {
		for _, md := range catalog.Models(p) {
			if !md.CanThink() || !md.SupportsEffort() {
				continue
			}
			checked++
			for _, level := range md.EffortLevels {
				if got := EffectiveEffort(p, md.ID, level); got != level {
					t.Errorf("%s/%s: EffectiveEffort(%q) = %q, want it kept", p, md.ID, level, got)
				}
			}
			def := ""
			if slices.Contains(md.EffortLevels, DefaultEffort) {
				def = DefaultEffort
			}
			for _, level := range []string{"", "hgih", "HIGH"} {
				if got := EffectiveEffort(p, md.ID, level); got != def {
					t.Errorf("%s/%s: EffectiveEffort(%q) = %q, want the default %q", p, md.ID, level, got, def)
				}
			}
			// A known level the model does not take steps down to the
			// nearest one it does.
			for i, level := range KnownEffortLevels {
				if slices.Contains(md.EffortLevels, level) {
					continue
				}
				want := def
				for j := i - 1; j >= 0; j-- {
					if slices.Contains(md.EffortLevels, KnownEffortLevels[j]) {
						want = KnownEffortLevels[j]
						break
					}
				}
				if got := EffectiveEffort(p, md.ID, level); got != want {
					t.Errorf("%s/%s: EffectiveEffort(%q) = %q, want %q", p, md.ID, level, got, want)
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("catalog has no thinking models with effort levels to check")
	}
	if got := EffectiveEffort("anthropic", "no-such-model", "high"); got != "" {
		t.Errorf("unknown model: EffectiveEffort = %q, want empty", got)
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

// The concrete case behind the step-down rule, without restating it: a
// model that stops at xhigh gets xhigh for "max".
func TestMaxEffortOnAnXhighModelSendsXhigh(t *testing.T) {
	for _, p := range []string{"openai", "anthropic"} {
		for _, md := range catalog.Models(p) {
			if slices.Contains(md.EffortLevels, "xhigh") && !slices.Contains(md.EffortLevels, "max") {
				if got := EffectiveEffort(p, md.ID, "max"); got != "xhigh" {
					t.Errorf("%s/%s: EffectiveEffort(max) = %q, want xhigh", p, md.ID, got)
				}
				return
			}
		}
	}
	t.Skip("catalog has no model that stops at xhigh")
}
