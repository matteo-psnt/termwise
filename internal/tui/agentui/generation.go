package agentui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/agent"
	"github.com/matteo-psnt/termwise/internal/allowlist"
)

// turnState is the turn in flight.
type turnState struct {
	prompt    string             // what started it, for the exchange log
	startedAt time.Time          // for the elapsed counter
	activity  string             // what the agent is doing right now, shown while thinking
	events    <-chan agent.Event // nil when idle
	// streamIdx points at the thread entry the current text deltas are
	// appended to; -1 when none is open.
	streamIdx int
	// queued holds prompts typed while a turn was running. They are sent,
	// joined, as one prompt when the turn ends.
	queued           []string
	ctx              context.Context
	cancel           context.CancelFunc
	nextGeneration   uint64
	activeGeneration uint64
}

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
	m.turn.nextGeneration++
	m.turn.activeGeneration = m.turn.nextGeneration
	m.turn.startedAt = time.Now()
	m.turn.activity = ""
}

// setActivity records what the agent is about to do, so the thinking row can
// say "searching for handleKey" instead of "thinking...". A tool with no
// detail falls back to its bare name.
func (m *Model) setActivity(name, detail string) {
	if detail != "" {
		m.turn.activity = activityVerb(name) + " " + detail
		return
	}
	m.turn.activity = activityVerb(name)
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
	m.turn.cancel()
	m.turn.ctx, m.turn.cancel = newGenerationContext()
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
	m.turn.events = m.session.Run(m.turn.ctx, prompt)
	m.turn.streamIdx = -1
	return tea.Batch(m.spin.Tick, m.wrapActiveGeneration(readEvents(m.turn.events)))
}

// sessionConfig builds the session settings from the current model, effort
// and mode. It is applied at the start of every run, so /model and /effort
// take effect from the next prompt.
func (m Model) sessionConfig() agent.SessionConfig {
	return agent.SessionConfig{
		Model:         m.active.client,
		ProviderName:  m.active.provider,
		ModelID:       m.active.id,
		System:        m.system,
		Tools:         m.toolDefs,
		Effort:        m.effectiveEffort(),
		ContextWindow: m.active.contextWindow,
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
	if len(m.turn.queued) > 0 {
		draft := strings.Join(m.turn.queued, "\n\n")
		if cur := strings.TrimSpace(m.input.Value()); cur != "" {
			draft += "\n\n" + cur
		}
		m.turn.queued = nil
		m.input.SetValue(draft)
		m.input.CursorEnd()
	}
	m.refreshViewport()
}

func (m *Model) finishGeneration() {
	m.turn.activeGeneration = 0
	m.turn.activity = ""
	m.turn.events = nil
	m.stopOpenTools()
	m.turn.streamIdx = -1
}

func (m Model) wrapActiveGeneration(cmd tea.Cmd) tea.Cmd {
	return wrapGenerationCmd(m.turn.activeGeneration, cmd)
}

func (m Model) handleGenerationMsg(msg generationMsg) (tea.Model, tea.Cmd) {
	if msg.generation != m.turn.activeGeneration {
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
