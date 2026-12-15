package agentui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// thinkingMode covers stateThinking and stateJudging — waiting on the model
// or on the LLM safety judge. The input stays live: Enter queues what was
// typed and it is sent when the turn ends. Esc interrupts.
type thinkingMode struct{}

var thinkingKeys = append(keymap{
	{keys: []string{"esc"}, label: "esc", desc: "interrupt", run: Model.interruptTurn},
	{keys: []string{"enter"}, label: "↵", desc: "queue message", run: Model.queueInput},
	{keys: []string{"shift+enter", "alt+enter"}, run: Model.insertInputNewline},
}, scrollKeys...)

func (thinkingMode) handleKey(m Model, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if newM, cmd, ok := thinkingKeys.handle(m, msg); ok {
		return newM, cmd
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

// queueInput holds the typed text until the running turn ends. Slash
// commands are not queued: they act on the session the turn is using.
func (m Model) queueInput() (tea.Model, tea.Cmd) {
	text := strings.TrimSpace(m.input.Value())
	if text == "" || strings.HasPrefix(text, "/") {
		return m, nil
	}
	m.queued = append(m.queued, text)
	m.input.SetValue("")
	if m.promptHistory != nil {
		m.promptHistory.Push(text) //nolint:errcheck // Prompt history should not block queueing.
	}
	return m, nil
}

// interruptTurn cancels the in-flight model turn, adapting interruptActiveTurn
// to the keymap action signature.
func (m Model) interruptTurn() (tea.Model, tea.Cmd) {
	m.interruptActiveTurn()
	return m, nil
}

func (thinkingMode) renderInputRow(m Model, vpW int) string {
	spin := m.renderer.styles.Spinner.Render(m.spin.View())

	label := "thinking..."
	switch {
	case m.state == stateJudging:
		label = "checking safety of " + m.pending.command
	case m.activity != "":
		label = m.activity
	}

	elapsed := m.renderer.styles.ActionHints.Render(formatElapsed(m.turnStartedAt))
	queued := ""
	if n := len(m.queued); n > 0 {
		queued = m.renderer.styles.ActionHints.Render(fmt.Sprintf("  %d queued", n))
	}
	// Keep the elapsed counter from pushing the row past the viewport width.
	room := max(vpW-lipgloss.Width(spin)-lipgloss.Width(elapsed)-lipgloss.Width(queued)-4, 8)
	if lipgloss.Width(label) > room {
		label = truncateLabel(label, room)
	}
	status := " " + spin + " " + label + "  " + elapsed + queued
	return status + "\n" + idleMode{}.renderInputRow(m, vpW)
}

// formatElapsed reports how long the current turn has been running. It stays
// empty for the first couple of seconds so quick turns do not flash a counter.
func formatElapsed(start time.Time) string {
	if start.IsZero() {
		return ""
	}
	d := time.Since(start)
	if d < 2*time.Second {
		return ""
	}
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}

func truncateLabel(s string, width int) string {
	r := []rune(s)
	if width < 2 || len(r) <= width {
		return s
	}
	return string(r[:width-1]) + "…"
}

func (thinkingMode) helpBindings(_ Model) []binding {
	return thinkingKeys.help()
}
