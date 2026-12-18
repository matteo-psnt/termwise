package config

import (
	"os"
	"path/filepath"
	"testing"
)

// A config kept in a dotfiles repo and linked into ~/.config must stay a
// link: saving writes the file it points to.
func TestSaveConfigWritesThroughASymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "dotfiles", "termwise.toml")
	link := filepath.Join(dir, "config", "config.toml")
	for _, d := range []string{filepath.Dir(target), filepath.Dir(link)} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(target, []byte("selected_provider = \"openai\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	if err := SaveConfig(link, FileConfig{SelectedProvider: "anthropic"}); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("config.toml is no longer a symlink (err %v)", err)
	}
	cfg, _, err := LoadConfig(target)
	if err != nil || cfg.SelectedProvider != "anthropic" {
		t.Errorf("target = %+v, %v; want the saved config", cfg, err)
	}
	if entries, _ := os.ReadDir(filepath.Dir(link)); len(entries) != 1 {
		t.Errorf("config dir holds %d entries, want only the link", len(entries))
	}
}

// A link set up before its target exists, as a fresh dotfiles checkout can
// leave it, still points at the dotfiles copy after the first save.
func TestSaveConfigCreatesTheTargetOfADanglingLink(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "dotfiles"), 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "config.toml")
	if err := os.Symlink("dotfiles/termwise.toml", link); err != nil { // relative, as stow makes them
		t.Fatal(err)
	}
	if err := SaveConfig(link, FileConfig{SelectedProvider: "anthropic"}); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("config.toml is no longer a symlink (err %v)", err)
	}
	if cfg, _, err := LoadConfig(filepath.Join(dir, "dotfiles", "termwise.toml")); err != nil || cfg.SelectedProvider != "anthropic" {
		t.Errorf("target = %+v, %v", cfg, err)
	}
}
