package agentui

import (
	"context"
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
	model := m.model
	parent := m.ctx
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
	ch := m.events
	var cmds []tea.Cmd
	for _, ev := range msg.events {
		if cmd := m.applyEvent(ev); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	if msg.closed && m.events != nil && m.events == ch {
		// The run ended without saying how: its context was cancelled
		// from somewhere other than Esc. Don't leave the spinner running.
		m.finishGeneration()
		m.clearPendingTool()
		m.state = stateIdle
	}
	m.refreshViewport()
	if !msg.closed && m.events != nil && m.events == ch {
		cmds = append(cmds, m.wrapActiveGeneration(readEvents(m.events)))
	}
	return m, tea.Batch(cmds...)
}

func (m *Model) applyEvent(ev agent.Event) tea.Cmd {
	switch ev := ev.(type) {
	case agent.TextDelta:
		m.thinkIdx = -1
		if m.streamIdx < 0 {
			m.appendThreadEntries(AssistantEntry{})
			m.streamIdx = len(m.thread) - 1
		}
		e, _ := m.thread[m.streamIdx].(AssistantEntry)
		e.Content += ev.Text
		m.thread[m.streamIdx] = e
		m.activity = "writing"
	case agent.ThinkingDelta:
		if m.thinkIdx < 0 {
			m.appendThreadEntries(ThinkingEntry{})
			m.thinkIdx = len(m.thread) - 1
		}
		e, _ := m.thread[m.thinkIdx].(ThinkingEntry)
		e.Content += ev.Text
		m.thread[m.thinkIdx] = e
		m.activity = "thinking"
	case agent.ThinkingDone:
		m.thinkIdx = -1
	case agent.ToolStart:
		m.streamIdx, m.thinkIdx = -1, -1
		m.setActivity(ev.Name, ev.Detail)
		// The command and ask tools show up as their own entries (the
		// proposal, the question) rather than as tool calls.
		if ev.Name != tools.CommandDef.Name && ev.Name != tools.AskDef.Name {
			m.appendThreadEntries(ToolCallEntry{ID: ev.ID, Name: ev.Name, Detail: ev.Detail})
		}
	case agent.ToolEnd:
		if ev.Name != tools.CommandDef.Name && ev.Name != tools.AskDef.Name {
			m.insertToolResult(ev.ID, ToolResultEntry{Content: ev.Output, IsError: ev.IsError})
		}
	case agent.NeedsApproval:
		m.pending = pendingToolState{command: ev.Command, approve: ev.Reply}
		if m.llmJudge {
			m.state = stateJudging
			return tea.Batch(m.spin.Tick, m.wrapActiveGeneration(m.judgeCmd(ev.Command)))
		}
		m.state = stateApproval
	case agent.Ask:
		p := newPicker(ev.Question, ev.Options, ev.MultiSelect)
		m.pending = pendingToolState{answer: ev.Reply, picker: &p}
		if ev.Question != "" {
			m.appendThreadEntries(AssistantEntry{Content: ev.Question})
		}
		m.streamIdx = -1
		m.state = stateAskPicker
	case agent.Usage:
		m.contextTokens = ev.ContextTokens
	case agent.Done:
		return m.finishTurn(ev)
	case agent.Failed:
		m.finishGeneration()
		m.clearPendingTool()
		m.state = stateIdle
		m.appendThreadEntries(ErrorEntry{Content: providerErrMsg(ev.Err)})
		m.logExchange(history.ExchangeKindError, ev.Err.Error(), 0, nil)
		m.saveSession()
		return m.sendQueued()
	}
	return nil
}

// insertToolResult places a result directly under its call. Parallel calls
// finish in any order, so the result is not simply appended.
func (m *Model) insertToolResult(id string, res ToolResultEntry) {
	at := len(m.thread)
	for i := len(m.thread) - 1; i >= 0; i-- {
		if c, ok := m.thread[i].(ToolCallEntry); ok && c.ID == id {
			at = i + 1
			break
		}
	}
	m.thread = append(m.thread, nil)
	copy(m.thread[at+1:], m.thread[at:])
	m.thread[at] = res
	// Entries being streamed into may have moved down.
	if m.streamIdx >= at {
		m.streamIdx++
	}
	if m.thinkIdx >= at {
		m.thinkIdx++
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
		m.state = stateCommandProposal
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
	if len(m.queued) == 0 {
		return nil
	}
	text := strings.Join(m.queued, "\n\n")
	m.queued = nil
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
	m.state = stateApproval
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
	return m, tea.Batch(vpCmd, inputCmd)
}
