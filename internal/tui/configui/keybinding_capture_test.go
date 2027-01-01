package configui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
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
