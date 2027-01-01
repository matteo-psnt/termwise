package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/matteo-psnt/termwise/internal/cliname"
)

// Every shell the integration supports has to announce itself, or messages
// tell users with the integration to run `termwise config` instead of the
// shorter name they actually use.
func TestEveryShellSetupAnnouncesTheInvokedName(t *testing.T) {
	for shell, setup := range map[string]string{
		"zsh":  zshSetup("^T"),
		"bash": bashSetup("^T"),
		"fish": fishSetup("^T"),
	} {
		if !strings.Contains(setup, cliname.EnvVar) {
			t.Errorf("%s setup does not set %s", shell, cliname.EnvVar)
		}
		if !strings.Contains(setup, cliname.EnvVar+"=tw") && !strings.Contains(setup, cliname.EnvVar+" tw") {
			t.Errorf("%s setup sets %s to something other than tw", shell, cliname.EnvVar)
		}
	}
}

// The keybinding is pasted into a script the user's shell evals on start, so
// one with quote characters must not break its syntax: Alt+' is stored as \e'.
func TestShellSetupParsesWithQuotingKeybindings(t *testing.T) {
	for _, kb := range []string{"^T", `\e'`, `\e"`, `\e\`, `^\`} {
		for shell, setup := range map[string]string{"zsh": zshSetup(kb), "bash": bashSetup(kb)} {
			bin, err := exec.LookPath(shell)
			if err != nil {
				t.Logf("%s not installed; skipping", shell)
				continue
			}
			cmd := exec.Command(bin, "-n")
			cmd.Stdin = strings.NewReader(setup)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("%s setup for keybinding %q does not parse: %v\n%s", shell, kb, err, out)
			}
		}
	}
}

func TestShellSetupKeepsPlainBindingsUnchanged(t *testing.T) {
	if !strings.Contains(zshSetup("^T"), "\nbindkey '^T' _termwise_widget\n") {
		t.Error("zsh setup changed the bindkey line for ^T")
	}
	if !strings.Contains(bashSetup("^T"), `bind -x '"\C-t": _termwise_widget'`) {
		t.Error("bash setup changed the bind line for ^T")
	}
	if !strings.Contains(bashSetup(`\e"`), `bind -x '"\e\"": _termwise_widget'`) {
		t.Errorf("bash setup does not escape a quote in the key sequence:\n%s", bashSetup(`\e"`))
	}
}

// runInShell sources nothing of the user's: it runs script in an empty
// directory with a temporary home and a stand-in termwise that prints its
// arguments.
func runInShell(t *testing.T, script, shell string, args ...string) string {
	t.Helper()
	bin, err := exec.LookPath(shell)
	if err != nil {
		t.Skipf("%s not installed", shell)
	}
	home := t.TempDir()
	stub := "#!/bin/sh\nprintf 'tw'; printf ' [%s]' \"$@\"; echo\n"
	if err := os.WriteFile(filepath.Join(home, "termwise"), []byte(stub), 0o700); err != nil { //nolint:gosec // The stand-in has to be executable.
		t.Fatal(err)
	}
	cmd := exec.Command(bin, append(args, script)...)
	cmd.Dir = t.TempDir()
	cmd.Env = []string{"HOME=" + home, "ZDOTDIR=" + home, "XDG_CONFIG_HOME=" + home, "TERM=dumb",
		"PATH=" + home + string(os.PathListSeparator) + os.Getenv("PATH")}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v\n%s%s", shell, err, out, stderr.String())
	}
	return string(out)
}

// Setup runs twice because people re-source their rc file.
func TestShellWrapperPassesPromptThrough(t *testing.T) {
	const want = "tw [--session-id] [PID] [explain] [tar] [-xzf] [a b.tgz]\n" +
		"tw [--session-id] [PID] [what] [port] [is] [this?]\n" +
		"tw [--session-id] [PID]\n"
	const calls = "tw explain tar -xzf 'a b.tgz'\ntw what port is this?\ntw\n"
	pid := regexp.MustCompile(`\[\d+\]`)

	for _, tt := range []struct {
		shell, setup string
		args         []string
	}{
		// zsh expands aliases as it parses, so the calls need an eval of their
		// own to see the one setup defines, as later lines at a prompt do.
		{"zsh", zshSetup("^T"), []string{"-fc"}},
		{"bash", bashSetup("^T"), []string{"--norc", "-ic"}},
		{"fish", fishSetup("^T"), []string{"-Nc"}},
	} {
		t.Run(tt.shell, func(t *testing.T) {
			script := tt.setup + tt.setup + calls
			if tt.shell == "zsh" {
				script = "eval " + shQuote(tt.setup) + "\neval " + shQuote(tt.setup) + "\neval " + shQuote(calls)
			}
			if got := pid.ReplaceAllString(runInShell(t, script, tt.shell, tt.args...), "[PID]"); got != want {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func TestChangingTheKeyRemovesTheOldBinding(t *testing.T) {
	t.Run("zsh", func(t *testing.T) {
		got := runInShell(t, zshSetup("^T")+zshSetup("^G")+"bindkey | grep _termwise_widget", "zsh", "-fc")
		if want := "\"^G\" _termwise_widget\n"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
	t.Run("bash", func(t *testing.T) {
		got := runInShell(t, bashSetup("^T")+bashSetup("^G")+`[[ ${BASH_VERSINFO[0]} -lt 4 ]] && echo old || bind -X`,
			"bash", "--norc", "-ic")
		if got == "old\n" {
			t.Skip("the widget is not bound before bash 4")
		}
		// bash 5.3 lists the key without the colon.
		if want := "\"\\C-g\" \"_termwise_widget\"\n"; strings.ReplaceAll(got, `": `, `" `) != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
	t.Run("fish", func(t *testing.T) {
		got := runInShell(t, fishSetup("^T")+fishSetup("^G")+"bind --user | string match '*_termwise_widget'", "fish", "-Nc")
		if want := "bind ctrl-g _termwise_widget\nbind -M insert ctrl-g _termwise_widget\n"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
}
