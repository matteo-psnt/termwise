package agentui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/history"
)

func (m Model) quit() (tea.Model, tea.Cmd) {
	m.suggestionCancel()
	m.cancel()
	m.waitForRun()
	m.saveSession()
	m.quitting = true
	return m, tea.Quit
}

// quitWait bounds how long quitting waits for a cancelled run to unwind.
const quitWait = time.Second

// waitForRun drains a cancelled run's events until its channel closes, so the
// history it leaves (the interrupted note included) is what gets saved.
func (m *Model) waitForRun() {
	if m.events == nil {
		return
	}
	deadline := time.After(quitWait)
	for {
		select {
		case _, ok := <-m.events:
			if !ok {
				return
			}
		case <-deadline:
			return
		}
	}
}

// saveSession persists the current conversation to disk if a session ID is set.
func (m *Model) saveSession() {
	if m.sessionStore == nil || m.sessionID == "" {
		return
	}
	msgs := m.session.History()
	if len(msgs) == 0 {
		return
	}
	s := history.Session{
		ID:           m.sessionID,
		ProviderName: m.providerName,
		ModelID:      m.modelID,
		Messages:     msgs,
		Thread:       serializeThread(m.thread),
	}
	m.sessionStore.Save(s) //nolint:errcheck // Session persistence is best-effort during UI updates.
}
