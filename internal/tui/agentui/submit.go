package agentui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/config"
)

// submitMessage shows the user's message and starts a turn with it.
func (m Model) submitMessage(text string) (tea.Model, tea.Cmd) {
	return m.beginTurn(text)
}

func (m *Model) beginTurn(text string) (tea.Model, tea.Cmd) {
	m.resetSuggestionContext()
	m.clearSuggestion()
	m.clearShellCommand()

	// Attach stdin to the first user message if present.
	content := text
	if m.stdin != "" {
		content = text + "\n\n" + m.stdin
		m.stdin = ""
	}

	m.thread = append(m.thread, UserEntry{Content: text})
	m.turnPrompt = content
	m.beginGeneration()
	m.state = stateThinking
	m.refreshViewport()
	return *m, m.startRun(content)
}

// effectiveEffort returns the effort to send: configured value, or the default
// for thinking-capable models, or empty for models without thinking support.
func (m Model) effectiveEffort() string {
	return config.EffectiveEffort(m.providerName, m.modelID, m.effort)
}
