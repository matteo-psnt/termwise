package agentui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/config"
)

// submitMessage shows the user's message and starts a turn with it. Sending
// one brings the thread back to the bottom; a queued prompt, which goes out on
// its own later, leaves the reader where they are.
func (m Model) submitMessage(text string) (tea.Model, tea.Cmd) {
	m.userScrolled = false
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
	m.turn.prompt = content
	m.beginGeneration()
	m.state = stateThinking
	m.refreshViewport()
	return *m, m.startRun(content)
}

// effectiveEffort returns the effort to send: configured value, or the default
// for thinking-capable models, or empty for models without thinking support.
func (m Model) effectiveEffort() string {
	return config.EffectiveEffort(m.active.provider, m.active.id, m.active.effort)
}

// handleInitialPrompt sends the prompt tw was started with.
func (m Model) handleInitialPrompt(prompt string) (tea.Model, tea.Cmd) {
	if m.state != stateIdle {
		return m, nil
	}
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return m, nil
	}
	m.initialPrompt = ""
	if m.hist.prompts != nil {
		m.hist.prompts.Push(prompt) //nolint:errcheck // Prompt history should not block sending a message.
	}
	return m.submitMessage(prompt)
}

func (m Model) submitCurrentInput() (tea.Model, tea.Cmd) {
	// Backslash-Enter is the portable newline fallback: a trailing "\" turns
	// Enter into a line break instead of a submit, for terminals that can't
	// report a real Shift+Enter.
	if v := m.input.Value(); strings.HasSuffix(v, "\\") {
		m.input.SetValue(v[:len(v)-1] + "\n")
		m.input.MoveToEnd()
		return m, nil
	}
	text := strings.TrimSpace(m.input.Value())
	if text == "" {
		return m, nil
	}
	m.input.SetValue("")
	m.hist.idx = -1
	m.hist.draft = ""
	if m.hist.prompts != nil {
		m.hist.prompts.Push(text) //nolint:errcheck // Prompt history should not block sending a message.
	}
	if strings.HasPrefix(text, "/") {
		return m.dispatchSlashCommand(text)
	}
	return m.submitMessage(text)
}
