package agentui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// The arrow keys move the slash dropdown's highlight, and esc closes it.
func TestSlashDropdownArrowsAndEsc(t *testing.T) {
	m := newEventTestModel(t)
	m.state = stateIdle
	m.hist.idx = -1
	m.input.SetValue("/")
	if len(m.visibleSlashMatches()) < 2 {
		t.Fatal("want the dropdown open with several rows")
	}
	m = pressKeys(t, m, idleMode{}, downKey, downKey)
	if m.slashSel.cursor != 2 {
		t.Fatalf("cursor = %d after two downs, want 2", m.slashSel.cursor)
	}
	m = pressKeys(t, m, idleMode{}, tea.KeyPressMsg{Code: tea.KeyUp})
	if m.slashSel.cursor != 1 {
		t.Fatalf("cursor = %d after up, want 1", m.slashSel.cursor)
	}
	m = pressKeys(t, m, idleMode{}, escKey)
	if len(m.visibleSlashMatches()) != 0 {
		t.Error("esc should close the dropdown")
	}
}
