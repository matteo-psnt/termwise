package configui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestReservedKeyIsRefused(t *testing.T) {
	m := newKeybindingCapture("^T", newStylesForTheme(true, ""))
	m, _ = m.Update(tea.KeyPressMsg{Code: 'g', Mod: tea.ModCtrl})
	m, _ = m.Update(tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl})
	// Enter must not save either key: the screen is waiting for another one.
	m, _ = m.Update(enterKey)
	if m.done || m.result != "" {
		t.Fatalf("saved %q", m.result)
	}
	m, _ = m.Update(tea.KeyPressMsg{Code: 'k', Mod: tea.ModCtrl})
	m, _ = m.Update(enterKey)
	if m.result != "^K" {
		t.Errorf("result = %q, want ^K", m.result)
	}
}

func TestReloadHintFollowsTheShell(t *testing.T) {
	for shell, want := range map[string]string{
		"/bin/zsh":               `eval "$(termwise init zsh)"`,
		"/opt/homebrew/bin/bash": `eval "$(termwise init bash)"`,
		"/opt/homebrew/bin/fish": "termwise init fish | source",
		"/bin/tcsh":              "",
		"":                       "",
	} {
		t.Setenv("SHELL", shell)
		m := newKeybindingCapture("^T", newStylesForTheme(true, ""))
		m, _ = m.Update(tea.KeyPressMsg{Code: 'g', Mod: tea.ModCtrl})
		view := ansi.Strip(m.View(80))
		if !strings.Contains(view, want) || (want == "" && strings.Contains(view, "termwise init")) {
			t.Errorf("SHELL=%q: want %q in:\n%s", shell, want, view)
		}
	}
}
