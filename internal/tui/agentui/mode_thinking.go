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
	m.typeahead.lastKey = time.Now()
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
	m.turn.queued = append(m.turn.queued, text)
	m.input.SetValue("")
	if m.hist.prompts != nil {
		m.hist.prompts.Push(text) //nolint:errcheck // Prompt history should not block queueing.
	}
	return m, nil
}

// interruptTurn cancels the in-flight model turn, adapting interruptActiveTurn
// to the keymap action signature.
func (m Model) interruptTurn() (tea.Model, tea.Cmd) {
	m.interruptActiveTurn()
	return m, nil
}

// The input stays as it is when idle: the working line sits above it.
func (thinkingMode) renderInputRow(m Model, vpW int) string {
	return idleMode{}.renderInputRow(m, vpW)
}

// renderWorking draws what the running turn is doing, above the input box:
//
//	⠹ Reading scripts/deploy.sh · 5s · esc to stop
//	  ↳ then check the staging job too  queued
//
// followed by a blank row. It is empty when no turn runs.
func (m Model) renderWorking(w int) string {
	if m.state != stateThinking && m.state != stateJudging {
		return ""
	}
	dim := m.renderer.styles.ActionHints
	spin := m.renderer.styles.Spinner.Render(m.spin.View())

	label := "Thinking"
	switch {
	case m.state == stateJudging:
		label = "Checking safety of " + m.pending.command
	case m.turn.activity != "":
		label = upperFirst(m.turn.activity)
	}
	tail := " · esc to stop"
	if elapsed := formatElapsed(m.turn.startedAt); elapsed != "" {
		tail = " · " + elapsed + tail
	}
	// Keep the time and the hint: the label gives way.
	room := max(w-lipgloss.Width(spin)-lipgloss.Width(tail)-3, 8)
	rows := []string{" " + spin + " " + truncateLabel(firstLine(label), room) + dim.Render(tail)}

	const mark, note = "↳ ", "  queued"
	shown := m.turn.queued
	if len(shown) > maxQueuedRows {
		shown = shown[:maxQueuedRows-1]
	}
	for _, q := range shown {
		text := truncateLabel(firstLine(q), max(w-3-len(mark)-len(note), 8))
		rows = append(rows, "   "+dim.Render(mark+text)+m.renderer.styles.HelpDesc.Faint(true).Render(note))
	}
	if more := len(m.turn.queued) - len(shown); more > 0 {
		rows = append(rows, "   "+dim.Render(fmt.Sprintf("↳ +%d more", more))+m.renderer.styles.HelpDesc.Faint(true).Render(note))
	}
	return strings.Join(rows, "\n") + "\n"
}

// maxQueuedRows caps the queue's rows, so a long queue on a short terminal
// can't push the frame past the screen.
const maxQueuedRows = 3

// workingHeight is the rows renderWorking takes.
func (m Model) workingHeight() int {
	if m.state != stateThinking && m.state != stateJudging {
		return 0
	}
	return 2 + min(len(m.turn.queued), maxQueuedRows)
}

// firstLine is s up to its first newline, with "…" when more follows.
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i] + "…"
	}
	return s
}

func upperFirst(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	return strings.ToUpper(string(r[0])) + string(r[1:])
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
	return formatDuration(d)
}

// formatDuration reads "4s" or "2m05s", rounding under a second up to 1s.
func formatDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", max(int(d.Round(time.Second).Seconds()), 1))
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
