package config

import (
	"strings"
	"testing"
	"time"
)

// cmdAuth is an api_key_cmd config for "openai". Callers clear
// OPENAI_API_KEY first: ResolveAuth falls back to it when the command fails.
func cmdAuth(t *testing.T, cmd string) ProviderConfig {
	t.Helper()
	t.Setenv("OPENAI_API_KEY", "")
	return ProviderConfig{Auth: "cmd", APIKeyCmd: cmd}
}

// A password manager waiting to be unlocked must not hang tw for ever.
func TestAPIKeyCmdTimesOut(t *testing.T) {
	orig := apiKeyCmdTimeout
	apiKeyCmdTimeout = 200 * time.Millisecond
	t.Cleanup(func() { apiKeyCmdTimeout = orig })

	start := time.Now()
	_, err := ResolveAuth("openai", cmdAuth(t, "sleep 30"))
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Errorf("err = %v, want a timeout", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("took %s to give up", d)
	}
}

// A command that prints the key and leaves a background child holding stdout
// still gives the key, promptly.
func TestAPIKeyCmdBackgroundChildKeepsTheKey(t *testing.T) {
	start := time.Now()
	ra, err := ResolveAuth("openai", cmdAuth(t, "echo sk-test; sleep 5 &"))
	if err != nil || ra.APIKey != "sk-test" {
		t.Errorf("ResolveAuth = %q, %v; want sk-test", ra.APIKey, err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("waited %s for the background child", d)
	}
}

// The command reads nothing from the terminal: a prompt for input gets EOF
// instead of waiting for keys tw itself is reading.
func TestAPIKeyCmdGetsNoStdin(t *testing.T) {
	ra, err := ResolveAuth("openai", cmdAuth(t, `read -r x; echo "k${x}"`))
	if err != nil || ra.APIKey != "k" {
		t.Errorf("ResolveAuth = %q, %v; want k", ra.APIKey, err)
	}
}

// A failing command's stderr is cut to its first line: password managers can
// print a lot, and it ends up on screen and in bug reports.
func TestAPIKeyCmdErrorShowsOneLine(t *testing.T) {
	_, err := ResolveAuth("openai", cmdAuth(t, `printf '\nvault is locked\nsecret detail line\n' >&2; exit 1`))
	if err == nil {
		t.Fatal("want an error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "api_key_cmd failed: vault is locked") || strings.Contains(msg, "secret detail") {
		t.Errorf("err = %q", msg)
	}
	_, err = ResolveAuth("openai", cmdAuth(t, `printf '%0500d' 0 >&2; exit 1`))
	if err == nil || len([]rune(err.Error())) > 260 {
		t.Errorf("long stderr not cut: %d runes", len([]rune(err.Error())))
	}
}
