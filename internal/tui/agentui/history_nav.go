package agentui

import (
	"strings"

	"github.com/matteo-psnt/termwise/internal/history"
)

// promptHistoryNav is the prompt history and how far back in it the user is.
type promptHistoryNav struct {
	prompts *history.PromptHistory
	idx     int    // -1 when not browsing
	draft   string // what was typed before browsing started
}

// cancelHistoryNav exits prompt-history browsing, discarding the saved draft.
func (m *Model) cancelHistoryNav() {
	m.hist.idx = -1
	m.hist.draft = ""
}

// historyBack moves one step older in prompt history.
func (m Model) historyBack() Model {
	if m.hist.prompts == nil {
		return m
	}
	entries := m.hist.prompts.Entries()
	if len(entries) == 0 {
		return m
	}
	if m.hist.idx < 0 {
		// Save the current draft before navigating.
		m.hist.draft = m.input.Value()
	}
	next := m.hist.idx + 1
	if next >= len(entries) {
		return m
	}
	m.hist.idx = next
	m.input.SetValue(entries[m.hist.idx])
	m.input.CursorEnd()
	return m
}

// historyForward moves one step newer in prompt history, restoring the draft
// when moving past the most recent entry.
func (m Model) historyForward() Model {
	if m.hist.idx < 0 {
		return m
	}
	m.hist.idx--
	if m.hist.idx < 0 {
		m.input.SetValue(m.hist.draft)
		m.hist.draft = ""
	} else if m.hist.prompts != nil {
		entries := m.hist.prompts.Entries()
		if m.hist.idx < len(entries) {
			m.input.SetValue(entries[m.hist.idx])
		}
	}
	m.input.CursorEnd()
	return m
}

// enterHistSearch switches to stateHistSearch and seeds the initial match list.
func (m Model) enterHistSearch() Model {
	if m.hist.idx < 0 {
		m.hist.draft = m.input.Value()
	}
	// Search takes over from up/down browsing, which saved the draft already.
	m.hist.idx = -1
	m.histSearch = histSearchState{}
	m.state = stateHistSearch
	// Seed matches from current input value as query.
	m.histSearch.query = m.input.Value()
	m.histSearch.matches = m.filterHistory(m.histSearch.query)
	m.histSearch.idx = 0
	if len(m.histSearch.matches) > 0 {
		m.input.SetValue(m.histSearch.matches[0])
		m.input.CursorEnd()
	}
	return m
}

// filterHistory returns history entries that contain query as a substring,
// in newest-first order.
func (m Model) filterHistory(query string) []string {
	if m.hist.prompts == nil {
		return nil
	}
	entries := m.hist.prompts.Entries()
	if query == "" {
		return entries
	}
	var out []string
	q := strings.ToLower(query)
	for _, e := range entries {
		if strings.Contains(strings.ToLower(e), q) {
			out = append(out, e)
		}
	}
	return out
}
