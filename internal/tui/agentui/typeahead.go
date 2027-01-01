package agentui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

const (
	// typingPause is how long the keys must rest before someone who was
	// typing when a prompt opened is taken to be answering it.
	typingPause = 700 * time.Millisecond
	// promptSettle is how long a prompt ignores keys when nobody was typing:
	// less time than it takes to read one.
	promptSettle = 300 * time.Millisecond
)

// typeahead keeps keys meant for the message being typed from answering a
// prompt that opens under them.
type typeahead struct {
	lastKey   time.Time // the last key typed into the message
	typing    bool      // a message was being typed when the prompt opened
	holdUntil time.Time // until then, keys do not answer the prompt
}

// openPrompt shows a prompt the agent, not the user, brought up.
func (m *Model) openPrompt(state tuiState) {
	m.state = state
	now := time.Now()
	m.typeahead.typing = now.Sub(m.typeahead.lastKey) < typingPause
	m.typeahead.holdUntil = now.Add(promptSettle)
	if m.typeahead.typing {
		m.typeahead.holdUntil = now.Add(typingPause)
	}
}

// holdKey takes a key that came too soon to be an answer, and reports whether
// it did. Typing goes on into the message, except that Enter does not send
// it. Esc always gets through: it never approves anything.
func (m *Model) holdKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	now := time.Now()
	if !now.Before(m.typeahead.holdUntil) {
		return nil, false
	}
	if msg.String() == "esc" {
		m.typeahead.holdUntil = time.Time{}
		return nil, false
	}
	if !m.typeahead.typing {
		return nil, true
	}
	m.typeahead.holdUntil = now.Add(typingPause)
	if msg.String() == "enter" {
		return nil, true
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return cmd, true
}
