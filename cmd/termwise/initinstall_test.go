package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/matteo-psnt/termwise/internal/testenv"
)

func TestStartupFile(t *testing.T) {
	for _, tt := range []struct {
		name, shell, goos string
		env               map[string]string // values are relative to home
		existing          []string
		want              string
	}{
		{name: "zsh", shell: "zsh", want: ".zshrc"},
		{name: "zsh with ZDOTDIR", shell: "zsh", env: map[string]string{"ZDOTDIR": "z"}, want: "z/.zshrc"},
		{name: "fish", shell: "fish", want: ".config/fish/config.fish"},
		{name: "fish with XDG_CONFIG_HOME", shell: "fish", env: map[string]string{"XDG_CONFIG_HOME": "x"}, want: "x/fish/config.fish"},
		{name: "bash on Linux", shell: "bash", goos: "linux", existing: []string{".bash_profile"}, want: ".bashrc"},
		{name: "bash on macOS", shell: "bash", goos: "darwin", existing: []string{".bashrc"}, want: ".bash_profile"},
		{name: "bash on macOS with .profile", shell: "bash", goos: "darwin", existing: []string{".profile"}, want: ".profile"},
		{name: "bash on macOS with two", shell: "bash", goos: "darwin", existing: []string{".profile", ".bash_login"}, want: ".bash_login"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			testenv.Isolate(t)
			home := os.Getenv("HOME")
			for key, dir := range tt.env {
				t.Setenv(key, filepath.Join(home, dir))
			}
			for _, name := range tt.existing {
				writeTestConfig(t, filepath.Join(home, name), "")
			}
			got, err := startupFile(tt.shell, tt.goos)
			if want := filepath.Join(home, tt.want); err != nil || got != want {
				t.Errorf("got %q, %v; want %q", got, err, want)
			}
		})
	}
}

func TestAddSetupLine(t *testing.T) {
	line := setupLine("zsh") + "\n"
	for _, tt := range []struct{ name, before, want string }{
		{"empty", "", line},
		{"final newline", "a=1\n", "a=1\n" + line},
		{"no final newline", "a=1", "a=1\n" + line},
		{"commented out", "  # eval \"$(termwise init zsh)\"\n", "  # eval \"$(termwise init zsh)\"\n" + line},
		{"in a trailing comment", "a=1 # termwise init zsh\n", "a=1 # termwise init zsh\n" + line},
		{"another shell", "termwise init bash\n", "termwise init bash\n" + line},
		{"README line", "eval \"$(termwise init zsh)\"     # ~/.zshrc\n", ""},
		{"indented", "if true; then\n\teval \"$(command termwise init zsh)\"\nfi\n", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), ".zshrc")
			writeTestConfig(t, path, tt.before)
			want := tt.want
			if want == "" {
				want = tt.before
			}
			// The second run must change nothing.
			for _, wantAdded := range []bool{tt.want != "", false} {
				added, err := addSetupLine(path, "zsh")
				if err != nil || added != wantAdded {
					t.Errorf("added = %v, %v; want %v", added, err, wantAdded)
				}
				if got := readFile(t, path); got != want {
					t.Errorf("file is %q, want %q", got, want)
				}
			}
		})
	}
}

func TestAddSetupLineFollowsSymlinkAndKeepsMode(t *testing.T) {
	dir := t.TempDir()
	target, link := filepath.Join(dir, "dotfiles", "zshrc"), filepath.Join(dir, ".zshrc")
	writeTestConfig(t, target, "a=1\n")
	if err := os.Chmod(target, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := addSetupLine(link, "zsh"); err != nil {
		t.Fatal(err)
	}
	if got, want := readFile(t, target), "a=1\n"+setupLine("zsh")+"\n"; got != want {
		t.Errorf("target is %q, want %q", got, want)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link was replaced: %v, %v", info, err)
	}
	if info, err := os.Stat(target); err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("permissions changed: %v, %v", info, err)
	}
}

// With no shell named, $SHELL decides; the directory and file may not exist.
func TestInstallInitUsesLoginShell(t *testing.T) {
	testenv.Isolate(t)
	t.Setenv("SHELL", "/opt/homebrew/bin/fish")
	path := filepath.Join(os.Getenv("HOME"), ".config", "fish", "config.fish")
	for _, want := range []string{"Added the setup line to " + path + "\n", "Already set up in " + path + "\n"} {
		var out strings.Builder
		if err := installInit(&out, ""); err != nil || !strings.HasPrefix(out.String(), want) {
			t.Errorf("got %q, %v; want prefix %q", out.String(), err, want)
		}
	}
	if got, want := readFile(t, path), setupLine("fish")+"\n"; got != want {
		t.Errorf("file is %q, want %q", got, want)
	}
}

// The line is silent and succeeds once termwise is gone.
func TestSetupLineWithoutTermwise(t *testing.T) {
	for _, tt := range []struct {
		shell, status string
		args          []string
	}{
		{"zsh", "$?", []string{"-fc"}},
		{"bash", "$?", []string{"--norc", "-c"}},
		{"fish", "$status", []string{"-Nc"}},
	} {
		t.Run(tt.shell, func(t *testing.T) {
			script := strings.ReplaceAll(setupLine(tt.shell), "termwise", "termwise-gone") + "\necho " + tt.status
			if got := runInShell(t, script, tt.shell, tt.args...); got != "0\n" {
				t.Errorf("got %q, want only status 0", got)
			}
		})
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
