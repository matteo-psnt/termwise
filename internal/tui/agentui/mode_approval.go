package agentui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/allowlist"
	"github.com/matteo-psnt/termwise/internal/tui/list"
	"github.com/matteo-psnt/termwise/internal/tui/look"
)

// approvalMode is active when a bash command is awaiting user approval.
type approvalMode struct{}

var approvalActions = []look.Item{
	{Title: "Run", Key: "y"},
	{Title: "Skip", Key: "n"},
}

var approvalKeys = keymap{
	{keys: []string{"y", "1"}, label: "y", desc: "run command", run: Model.approvePendingBash},
	{keys: []string{"n", "esc", "2"}, label: "n", desc: "skip", run: Model.denyPendingBash},
}

func (approvalMode) handleKey(m Model, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if d := list.StepAcross(msg.String()); d != 0 {
		m.pending.choice = min(max(m.pending.choice+d, 0), len(approvalActions)-1)
		return m, nil
	}
	if msg.String() == "enter" {
		return approvalKeys[m.pending.choice].run(m)
	}
	newM, cmd, _ := approvalKeys.handle(m, msg)
	return newM, cmd
}

func (approvalMode) renderInputRow(m Model, vpW int) string {
	s := m.renderer.look
	cmd := m.pending.command
	body := m.commandLines(cmd, look.Inner(vpW))
	// Say why this one stopped, so approving is a judgement rather than a reflex.
	if reason := allowlist.ApprovalReason(cmd); reason != "" {
		body = append(body, s.Prose(reason, vpW)...)
	}
	body = append(body, "")
	body = append(body, s.List(approvalActions, m.pending.choice, 0, len(approvalActions))...)
	return s.Panel(look.Panel{Title: "Run this command?", Body: body}, vpW)
}

func (approvalMode) helpBindings(_ Model) []binding {
	return approvalKeys.help()
}
