package agentui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/agent"
)

// pendingToolState is a tool call waiting on the user: a bash command to
// approve, or an ask question to answer. Each reply channel is answered once
// and then cleared, so a repeated key press can never send twice.
type pendingToolState struct {
	command string
	approve chan<- agent.Decision
	answer  chan<- string
	picker  *picker
	// choice is the approval prompt's selected row: 0 run, 1 skip.
	choice int
}

func (m *Model) appendThreadEntries(entries ...ThreadEntry) {
	m.thread = append(m.thread, entries...)
}

func (m *Model) clearPendingTool() {
	m.pending = pendingToolState{}
}

func (m *Model) decide(d agent.Decision) {
	if m.pending.approve != nil {
		select {
		case m.pending.approve <- d:
		default:
		}
	}
	m.clearPendingTool()
}

func (m Model) approvePendingBash() (tea.Model, tea.Cmd) {
	m.decide(agent.Decision{Approved: true})
	m.state = stateThinking
	return m, m.spin.Tick
}

func (m Model) denyPendingBash() (tea.Model, tea.Cmd) {
	m.decide(agent.Decision{})
	m.state = stateThinking
	return m, m.spin.Tick
}

// answerAsk sends the user's answer to the model's ask tool.
func (m Model) answerAsk(answer string) (tea.Model, tea.Cmd) {
	if m.pending.answer != nil {
		select {
		case m.pending.answer <- answer:
		default:
		}
	}
	m.clearPendingTool()
	m.state = stateThinking
	return m, m.spin.Tick
}
