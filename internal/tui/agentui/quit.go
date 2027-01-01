package agentui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/history"
)

// savedSession is where the conversation is kept between runs.
type savedSession struct {
	store *history.SessionStore
	id    string
	// exchanges is an append-only record of completed turns, for judging
	// output quality later.
	exchanges *history.ExchangeLog
}

func (m Model) quit() (tea.Model, tea.Cmd) {
	m.suggest.cancel()
	m.turn.cancel()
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
	if m.turn.events == nil {
		return
	}
	deadline := time.After(quitWait)
	for {
		select {
		case _, ok := <-m.turn.events:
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
	if m.saved.store == nil || m.saved.id == "" {
		return
	}
	msgs := m.session.History()
	if len(msgs) == 0 {
		return
	}
	s := history.Session{
		ID:           m.saved.id,
		ProviderName: m.active.provider,
		ModelID:      m.active.id,
		Messages:     msgs,
		Thread:       serializeThread(m.thread),
	}
	m.saved.store.Save(s) //nolint:errcheck // Session persistence is best-effort during UI updates.
}
