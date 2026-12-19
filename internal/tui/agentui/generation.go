package agentui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/agent"
	"github.com/matteo-psnt/termwise/internal/allowlist"
)

// generationMsg wraps a downstream message with the generation token it
// belongs to. Stale messages (with a different generation than the active one)
// are dropped, so an interrupted turn cannot resurrect itself.
type generationMsg struct {
	generation uint64
	msg        tea.Msg
}

func newGenerationContext() (context.Context, context.CancelFunc) {
	return context.WithCancel(context.Background())
}

func newSuggestionContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 8*time.Second)
}

// wrapGenerationCmd tags every message produced by cmd with the given
// generation token. nil msgs and nil cmds are passed through unchanged.
func wrapGenerationCmd(generation uint64, cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	return func() tea.Msg {
		msg := cmd()
		if msg == nil {
			return nil
		}
		return generationMsg{generation: generation, msg: msg}
	}
}

func (m *Model) beginGeneration() {
	m.resetGenerationContext()
	m.nextGeneration++
	m.activeGeneration = m.nextGeneration
	m.turnStartedAt = time.Now()
	m.activity = ""
}

// setActivity records what the agent is about to do, so the thinking row can
// say "searching for handleKey" instead of "thinking...". A tool with no
// detail falls back to its bare name.
func (m *Model) setActivity(name, detail string) {
	if detail != "" {
		m.activity = activityVerb(name) + " " + detail
		return
	}
	m.activity = activityVerb(name)
}

// activityVerb reads as a present participle in the status row.
func activityVerb(tool string) string {
	switch tool {
	case "read":
		return "reading"
	case "bash":
		return "running"
	case "grep":
		return "searching for"
	case "glob":
		return "looking for"
	case "command":
		return "preparing command"
	case "ask":
		return "asking"
	default:
		return tool
	}
}

func (m *Model) resetGenerationContext() {
	m.cancel()
	m.ctx, m.cancel = newGenerationContext()
}

// eventsMsg carries the events that were ready when the reader woke: the
// first one it waited for and any already queued behind it. Handling them as
// one batch is what coalesces a burst of text deltas into one re-render.
type eventsMsg struct {
	events []agent.Event
	closed bool
}

// maxEventBatch bounds a batch so one slow frame cannot swallow a whole reply.
const maxEventBatch = 256

// readEvents waits for the run's next event and collects whatever else is
// already waiting. It must keep being re-issued until the channel closes:
// the run blocks when its buffer is full, so a reader that stops early would
// stall it (Esc cancels the run first, which unblocks it).
func readEvents(ch <-chan agent.Event) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return eventsMsg{closed: true}
		}
		batch := []agent.Event{ev}
		for len(batch) < maxEventBatch {
			select {
			case ev, ok := <-ch:
				if !ok {
					return eventsMsg{events: batch, closed: true}
				}
				batch = append(batch, ev)
			default:
				return eventsMsg{events: batch}
			}
		}
		return eventsMsg{events: batch}
	}
}

// startRun sends prompt on the session and starts reading its events.
func (m *Model) startRun(prompt string) tea.Cmd {
	m.session.Configure(m.sessionConfig())
	m.events = m.session.Run(m.ctx, prompt)
	m.streamIdx, m.thinkIdx = -1, -1
	return tea.Batch(m.spin.Tick, m.wrapActiveGeneration(readEvents(m.events)))
}

// sessionConfig builds the session settings from the current model, effort
// and mode. It is applied at the start of every run, so /model and /effort
// take effect from the next prompt.
func (m Model) sessionConfig() agent.SessionConfig {
	return agent.SessionConfig{
		Model:         m.model,
		ProviderName:  m.providerName,
		ModelID:       m.modelID,
		System:        m.system,
		Tools:         m.toolDefs,
		Effort:        m.effectiveEffort(),
		ContextWindow: m.contextWindow,
		NeedsApproval: allowlist.NeedsApproval,
	}
}

func (m *Model) interruptActiveTurn() {
	m.resetGenerationContext()
	m.finishGeneration()
	m.clearPendingTool()
	m.state = stateIdle
	m.appendThreadEntries(ErrorEntry{Content: "Request interrupted."})
	// Anything typed during the turn goes back into the input rather than
	// being sent: the user just said stop.
	if len(m.queued) > 0 {
		draft := strings.Join(m.queued, "\n\n")
		if cur := strings.TrimSpace(m.input.Value()); cur != "" {
			draft += "\n\n" + cur
		}
		m.queued = nil
		m.input.SetValue(draft)
		m.input.CursorEnd()
	}
	m.refreshViewport()
}

func (m *Model) finishGeneration() {
	m.activeGeneration = 0
	m.activity = ""
	m.events = nil
	m.foldThinking()
	m.stopOpenTools()
	m.streamIdx = -1
}

func (m Model) wrapActiveGeneration(cmd tea.Cmd) tea.Cmd {
	return wrapGenerationCmd(m.activeGeneration, cmd)
}

func (m Model) handleGenerationMsg(msg generationMsg) (tea.Model, tea.Cmd) {
	if msg.generation != m.activeGeneration {
		return m, nil
	}

	switch inner := msg.msg.(type) {
	case eventsMsg:
		return m.handleEvents(inner)
	case judgmentMsg:
		return m.handleJudgmentMsg(inner)
	default:
		return m, nil
	}
}
