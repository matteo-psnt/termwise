package agentui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/history"
)

func historyScreen(t *testing.T, prompts ...string) Model {
	t.Helper()
	m := newScreen(t, stateIdle)
	m.promptHistory = history.NewPromptHistory(t.TempDir())
	for _, p := range prompts {
		if err := m.promptHistory.Push(p); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

var (
	upKey        = tea.KeyPressMsg{Code: tea.KeyUp}
	backspaceKey = tea.KeyPressMsg{Code: tea.KeyBackspace}
	ctrlRKey     = tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl}
)

func TestHistorySearchBackspaceDropsOneCharacter(t *testing.T) {
	m := update(t, historyScreen(t), ctrlRKey, key('f', "f"), key('é', "é"), backspaceKey)
	if m.histSearch.query != "f" {
		t.Errorf("query = %q, want %q", m.histSearch.query, "f")
	}
	if m = update(t, m, backspaceKey, backspaceKey); m.histSearch.query != "" {
		t.Errorf("query = %q, want it empty", m.histSearch.query)
	}
}

func TestHistorySearchWhileBrowsingKeepsTheDraft(t *testing.T) {
	m := historyScreen(t, "git status", "make test")
	m.input.SetValue("my draft")
	m = update(t, m, upKey, ctrlRKey, escKey)
	if got := m.input.Value(); got != "my draft" {
		t.Errorf("esc left %q, want the draft", got)
	}
}

// Search ends the browsing it started from: down after accepting a match
// must not swap the match for a neighbour of the entry browsed to.
func TestHistorySearchWhileBrowsingKeepsTheMatch(t *testing.T) {
	m := update(t, historyScreen(t, "git status", "make test"), upKey, upKey, ctrlRKey, enterKey, downKey)
	if got := m.input.Value(); got != "git status" {
		t.Errorf("down after accepting left %q, want the match", got)
	}
}
