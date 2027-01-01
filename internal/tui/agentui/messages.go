package agentui

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/agent"
	"github.com/matteo-psnt/termwise/internal/agent/tools"
	"github.com/matteo-psnt/termwise/internal/history"
	"github.com/matteo-psnt/termwise/internal/theme"
)

type judgmentMsg struct {
	safe bool
}

func (m Model) judgeCmd(command string) tea.Cmd {
	model := m.active.client
	parent := m.turn.ctx
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(parent, 10*time.Second)
		defer cancel()
		safe, err := agent.Judge(ctx, model, command)
		return judgmentMsg{safe: err == nil && safe}
	}
}

func (m Model) handleWindowSize(msg tea.WindowSizeMsg) (tea.Model, tea.Cmd) {
	settle := m.noteResize(msg.Width, msg.Height)
	m.width = msg.Width
	m.height = msg.Height
	vpW, vpH := m.viewportDims()
	if !m.ready {
		m.vp = viewport.New(viewport.WithWidth(vpW), viewport.WithHeight(vpH))
		// Every row is wrapped to the width, so there is nothing to scroll
		// sideways to.
		m.vp.SetHorizontalStep(0)
		m.ready = true
	} else {
		m.vp.SetWidth(vpW)
		m.vp.SetHeight(vpH)
	}
	m.input.SetWidth(vpW - 4)
	// glamour fixes the wrap width when the renderer is built, so a resize needs
	// a new one or the thread keeps wrapping to the old terminal.
	m.renderer = newRenderer(m.hasDarkBg, theme.Get(m.themeName), m.renderWidth())
	m.refreshViewport()
	return m, settle
}

// renderWidth is the column budget for rendered markdown: the viewport, less
// the gutter the thread indents entries by. Zero before the first
// WindowSizeMsg, which glamour reads as "do not wrap yet".
func (m Model) renderWidth() int {
	vpW, _ := m.viewportDims()
	if vpW <= threadGutter {
		return 0
	}
	return vpW - threadGutter
}

func (m Model) handleSpinnerTick(msg spinner.TickMsg) (tea.Model, tea.Cmd) {
	if m.state != stateThinking && m.state != stateJudging {
		return m, nil
	}
	var cmd tea.Cmd
	m.spin, cmd = m.spin.Update(msg)
	return m, cmd
}

// handleEvents applies a batch of run events, re-renders once, and keeps
// reading until the run's channel closes. Every event is handled in every
// state: a parallel read can finish while an approval is on screen.
func (m Model) handleEvents(msg eventsMsg) (tea.Model, tea.Cmd) {
	// The batch belongs to this channel. An event in it can end the turn and
	// start the next one (a queued prompt), which swaps m.events; after that
	// the close and the re-read below are about a run that is already over.
	ch := m.turn.events
	var cmds []tea.Cmd
	for _, ev := range msg.events {
		if cmd := m.applyEvent(ev); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	if msg.closed && m.turn.events != nil && m.turn.events == ch {
		// The run ended without saying how: its context was cancelled
		// from somewhere other than Esc. Don't leave the spinner running.
		m.finishGeneration()
		m.clearPendingTool()
		m.state = stateIdle
	}
	m.refreshViewport()
	if !msg.closed && m.turn.events != nil && m.turn.events == ch {
		cmds = append(cmds, m.wrapActiveGeneration(readEvents(m.turn.events)))
	}
	return m, tea.Batch(cmds...)
}

func (m *Model) applyEvent(ev agent.Event) tea.Cmd {
	switch ev := ev.(type) {
	case agent.TextDelta:
		if m.turn.streamIdx < 0 {
			m.appendThreadEntries(AssistantEntry{})
			m.turn.streamIdx = len(m.thread) - 1
		}
		e, _ := m.thread[m.turn.streamIdx].(AssistantEntry)
		e.Content += ev.Text
		m.thread[m.turn.streamIdx] = e
		m.turn.activity = "writing"
	case agent.Retrying:
		if m.turn.streamIdx >= 0 {
			m.thread[m.turn.streamIdx] = AssistantEntry{}
		}
	case agent.ThinkingDelta:
		// Reasoning is not shown in the thread: the working line says so.
		m.turn.activity = "thinking"
	case agent.ToolStart:
		m.turn.streamIdx = -1
		detail := m.relativeDetail(ev.Name, ev.Detail)
		m.setActivity(ev.Name, detail)
		// The command and ask tools show up as their own entries (the
		// proposal, the question) rather than as tool calls.
		if ev.Name != tools.CommandDef.Name && ev.Name != tools.AskDef.Name {
			m.appendThreadEntries(ToolEntry{ID: ev.ID, Name: ev.Name, Detail: detail})
		}
	case agent.ToolEnd:
		if ev.Name != tools.CommandDef.Name && ev.Name != tools.AskDef.Name {
			m.finishTool(ev.ID, ev.Output, ev.IsError)
		}
	case agent.NeedsApproval:
		m.pending = pendingToolState{command: ev.Command, approve: ev.Reply}
		if m.llmJudge {
			m.state = stateJudging
			return tea.Batch(m.spin.Tick, m.wrapActiveGeneration(m.judgeCmd(ev.Command)))
		}
		m.openPrompt(stateApproval)
	case agent.Ask:
		p := newPicker(ev.Question, ev.Options, ev.MultiSelect)
		m.pending = pendingToolState{answer: ev.Reply, picker: &p}
		if ev.Question != "" {
			m.appendThreadEntries(AssistantEntry{Content: ev.Question})
		}
		m.turn.streamIdx = -1
		m.openPrompt(stateAskPicker)
	case agent.Usage:
		m.contextTokens = ev.ContextTokens
	case agent.Done:
		return m.finishTurn(ev)
	case agent.Failed:
		m.finishGeneration()
		m.clearPendingTool()
		m.state = stateIdle
		m.appendThreadEntries(ErrorEntry{Content: ev.Err.Error()})
		m.logExchange(history.ExchangeKindError, ev.Err.Error(), 0, nil)
		m.saveSession()
		return m.sendQueued()
	}
	return nil
}

// relativeDetail shows a path argument inside the project relative to it:
// the model often passes absolute ones. A shell command is left as it ran.
func (m Model) relativeDetail(tool, detail string) string {
	if m.dir.full == "" {
		return detail
	}
	switch tool {
	case "read", "grep", "glob":
		return strings.ReplaceAll(detail, m.dir.full+string(filepath.Separator), "")
	}
	return detail
}

// stopOpenTools marks every call still running as stopped: the turn ended
// (Esc, an error) before it did.
func (m *Model) stopOpenTools() {
	for i, e := range m.thread {
		if t, ok := e.(ToolEntry); ok && !t.Done {
			t.Done, t.Stopped = true, true
			m.thread[i] = t
		}
	}
}

// finishTool fills in the row of the call a result belongs to. Parallel
// calls finish in any order, so the row is found by the call's ID.
func (m *Model) finishTool(id, output string, isError bool) {
	for i := len(m.thread) - 1; i >= 0; i-- {
		if e, ok := m.thread[i].(ToolEntry); ok && e.ID == id {
			e.Done, e.Output, e.IsError = true, output, isError
			m.thread[i] = e
			return
		}
	}
}

func (m *Model) finishTurn(done agent.Done) tea.Cmd {
	m.finishGeneration()
	m.clearPendingTool()
	defer m.saveSession()
	if done.Proposal != "" {
		m.logExchange(history.ExchangeKindCommand, done.Proposal, done.Turns, done.Tools)
		m.setShellCommand(done.Proposal)
		m.appendThreadEntries(CommandEntry{Content: done.Proposal})
		m.proposal = proposalState{}
		m.openPrompt(stateCommandProposal)
		return m.sendQueued()
	}
	m.logExchange(history.ExchangeKindText, done.Text, done.Turns, done.Tools)
	m.clearShellCommand()
	m.state = stateIdle
	if cmd := m.sendQueued(); cmd != nil {
		return cmd
	}
	return m.startSuggestion()
}

// sendQueued sends whatever was typed during the turn that just ended.
func (m *Model) sendQueued() tea.Cmd {
	if len(m.turn.queued) == 0 {
		return nil
	}
	text := strings.Join(m.turn.queued, "\n\n")
	m.turn.queued = nil
	m.clearShellCommand()
	m.state = stateIdle
	_, cmd := m.beginTurn(text)
	return cmd
}

func (m Model) handleJudgmentMsg(msg judgmentMsg) (tea.Model, tea.Cmd) {
	if m.state != stateJudging {
		return m, nil
	}
	if msg.safe {
		return m.approvePendingBash()
	}
	m.openPrompt(stateApproval)
	return m, nil
}

func (m Model) updateViewportOnly(msg tea.Msg) (tea.Model, tea.Cmd) {
	var inputCmd tea.Cmd
	m.input, inputCmd = m.input.Update(msg)
	if m.state != stateIdle && m.state != stateThinking && m.state != stateJudging && m.state != stateCommandProposal {
		return m, inputCmd
	}
	var vpCmd tea.Cmd
	m.vp, vpCmd = m.vp.Update(msg)
	if _, ok := msg.(tea.MouseWheelMsg); ok {
		m.userScrolled = !m.vp.AtBottom()
	}
	return m, tea.Batch(vpCmd, inputCmd)
}
