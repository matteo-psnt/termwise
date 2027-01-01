package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/matteo-psnt/termwise/internal/provider"
	_ "github.com/matteo-psnt/termwise/internal/provider/builtin"
)

// isolateConfigEnv points HOME at a temp dir and clears provider keys from
// the environment, along with what would lead to the real shell startup files,
// returning where the config file would live.
func isolateConfigEnv(t *testing.T) string {
	t.Helper()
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

func writeTestConfig(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
