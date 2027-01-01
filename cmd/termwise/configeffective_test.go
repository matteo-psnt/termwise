package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"charm.land/fantasy"
	"github.com/spf13/cobra"

	"github.com/matteo-psnt/termwise/internal/config"
	"github.com/matteo-psnt/termwise/internal/provider"
)

// fakeModels is what the "fake" provider lists; tests set it.
var fakeModels func() ([]provider.Model, error)

func init() {
	provider.Register(provider.Info{
		Name: "fake", DisplayName: "Fake", DefaultEnvVar: "FAKE_API_KEY",
		NewModel:   func(provider.Config) (fantasy.LanguageModel, error) { return nil, errors.New("no model") },
		ListModels: func(context.Context, provider.Config) ([]provider.Model, error) { return fakeModels() },
	})
}

func serves(ids ...string) func() ([]provider.Model, error) {
	return func() ([]provider.Model, error) {
		var out []provider.Model
		for _, id := range ids {
			out = append(out, provider.Model{ID: id})
		}
		return out, nil
	}
}

// output runs fn and returns what it printed.
func output(t *testing.T, fn func()) (stdout, stderr string) {
	t.Helper()
	files := [2]*os.File{}
	for i := range files {
		f, err := os.CreateTemp(t.TempDir(), "out")
		if err != nil {
			t.Fatal(err)
		}
		files[i] = f
	}
	savedOut, savedErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = files[0], files[1]
	defer func() { os.Stdout, os.Stderr = savedOut, savedErr }()
	fn()
	var text [2]string
	for i, f := range files {
		_, _ = f.Seek(0, io.SeekStart)
		b, _ := io.ReadAll(f)
		_ = f.Close()
		text[i] = string(b)
	}
	return text[0], text[1]
}

func runCmd(t *testing.T, cmd *cobra.Command, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	stdout, stderr = output(t, func() { err = cmd.RunE(cmd, args) })
	return stdout, stderr, err
}

// With only an API key in the environment tw runs, so the config commands
// have to describe and change that setup too.
func TestConfigCommandsWithOnlyAnEnvironmentKey(t *testing.T) {
	path := isolateConfigEnv(t)
	t.Setenv("FAKE_API_KEY", "only-env")
	fakeModels = serves("m1", "m2")

	var ok bool
	out, _ := output(t, func() { ok = runDoctor(path) })
	// The catalog has no default model for a made-up provider.
	if strings.Contains(out, "File: not found") || !strings.Contains(out, "API key in the environment") {
		t.Errorf("doctor (ok=%v):\n%s", ok, out)
	}

	if err := configShowCmd.Flags().Set("json", "true"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = configShowCmd.Flags().Set("json", "false") })
	out, _, err := runCmd(t, configShowCmd)
	var shown showJSON
	if jsonErr := json.Unmarshal([]byte(out), &shown); err != nil || jsonErr != nil || shown.SelectedProvider != "fake" {
		t.Errorf("show --json: err=%v json=%v stdout=%q", err, jsonErr, out)
	}

	if out, _, err := runCmd(t, configModelListCmd); err != nil || out != "m1\nm2\n" {
		t.Errorf("model list: %q, %v", out, err)
	}
	if _, _, err := runCmd(t, configTestCmd); err != nil {
		t.Errorf("test: %v", err)
	}
	if _, _, err := runCmd(t, configModelSetCmd, "m2"); err != nil {
		t.Errorf("model set: %v", err)
	}
	cfg, exists, err := config.LoadConfig(path)
	if err != nil || !exists || cfg.SelectedProvider != "fake" || cfg.Providers["fake"].Model != "m2" {
		t.Errorf("saved config = %+v, exists=%v, err=%v", cfg, exists, err)
	}
}

func TestConfigShowFailsWithNothingConfigured(t *testing.T) {
	isolateConfigEnv(t)
	if out, _, err := runCmd(t, configShowCmd); err == nil {
		t.Errorf("show printed %q and succeeded", out)
	}
}

// A list fetched earlier says nothing about whether the key works now.
func TestChecksAskTheProviderEveryTime(t *testing.T) {
	path := isolateConfigEnv(t)
	t.Setenv("FAKE_API_KEY", "every-time")
	writeTestConfig(t, path, "selected_provider = \"fake\"\n[providers.fake]\nmodel = \"m\"\n")
	fakeModels = serves("m")
	if _, _, err := runCmd(t, configModelListCmd); err != nil { // fills the cache
		t.Fatal(err)
	}

	fakeModels = serves("m", "just-released")
	if _, _, err := runCmd(t, configModelSetCmd, "just-released"); err != nil {
		t.Errorf("model set: %v", err)
	}

	fakeModels = func() ([]provider.Model, error) { return nil, errors.New("key revoked") }
	if _, _, err := runCmd(t, configTestCmd); err == nil {
		t.Error("config test passed with a revoked key")
	}
	var ok bool
	out, _ := output(t, func() { ok = runDoctor(path) })
	if ok || !strings.Contains(out, "key revoked") {
		t.Errorf("doctor ok=%v:\n%s", ok, out)
	}
}

func TestChecksSayWhenTheConfiguredKeyFailed(t *testing.T) {
	path := isolateConfigEnv(t)
	t.Setenv("FAKE_API_KEY", "fallback")
	writeTestConfig(t, path, "selected_provider = \"fake\"\n[providers.fake]\nauth = \"cmd\"\napi_key_cmd = \"echo vault locked >&2; exit 1\"\nmodel = \"m\"\n")
	fakeModels = serves("m")

	out, _ := output(t, func() { runDoctor(path) })
	_, errOut, err := runCmd(t, configTestCmd)
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"doctor": out, "config test": errOut} {
		if !strings.Contains(text, "vault locked") || !strings.Contains(text, "using $FAKE_API_KEY instead") {
			t.Errorf("%s does not say the key came from the fallback:\n%s", name, text)
		}
	}
	if strings.Contains(errOut, "\033[K") || strings.Contains(errOut, "Testing") {
		t.Errorf("status line written to a file: %q", errOut)
	}
}

func TestAuthSummaryCutsOnACharacter(t *testing.T) {
	got := authSummary("fake", config.ProviderConfig{Auth: "cmd", APIKeyCmd: strings.Repeat("a", 36) + "ééééé"})
	if strings.ToValidUTF8(got, "") != got {
		t.Errorf("summary = %q", got)
	}
}
