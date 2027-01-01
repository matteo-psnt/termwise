package agentui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/matteo-psnt/termwise/internal/agent"
)

func pressKeys(t *testing.T, m Model, md mode, keys ...tea.KeyPressMsg) Model {
	t.Helper()
	for _, k := range keys {
		got, _ := md.handleKey(m, k)
		m = got.(Model)
	}
	return m
}

var (
	enterKey = tea.KeyPressMsg{Code: tea.KeyEnter}
	escKey   = tea.KeyPressMsg{Code: tea.KeyEscape}
	downKey  = tea.KeyPressMsg{Code: tea.KeyDown}
)

// Dismissing asks why; a reason goes back to the agent as the next message.
func TestDismissWithReasonStartsATurn(t *testing.T) {
	m := applyAll(newEventTestModel(t), agent.Done{Proposal: "kill 4121"})
	m = pressKeys(t, m, commandProposalMode{}, tea.KeyPressMsg{Code: 'd', Text: "d"})
	if !m.proposal.telling {
		t.Fatal("d should ask why not")
	}
	m = pressKeys(t, m, commandProposalMode{}, tea.KeyPressMsg{Code: 'u', Text: "u"}, tea.KeyPressMsg{Code: 's', Text: "s"}, tea.KeyPressMsg{Code: 'e', Text: "e"}, enterKey)
	if m.state != stateThinking || m.shellCommand != "" {
		t.Fatalf("state = %v, command = %q; want a new turn", m.state, m.shellCommand)
	}
	last, ok := m.thread[len(m.thread)-1].(UserEntry)
	if !ok || last.Content != "use" {
		t.Errorf("last entry = %#v, want the reason as a user message", m.thread[len(m.thread)-1])
	}
}

func TestDismissWithoutReasonJustDismisses(t *testing.T) {
	m := applyAll(newEventTestModel(t), agent.Done{Proposal: "kill 4121"})
	m = pressKeys(t, m, commandProposalMode{}, escKey, enterKey)
	if m.state != stateIdle || m.shellCommand != "" || m.proposal.telling {
		t.Fatalf("state = %v, command = %q, telling = %v", m.state, m.shellCommand, m.proposal.telling)
	}
}

func TestApprovalEnterActsOnTheSelectedRow(t *testing.T) {
	m := newEventTestModel(t)
	reply := make(chan agent.Decision, 1)
	m = applyAll(m, agent.NeedsApproval{ID: "1", Command: "make", Reply: reply})
	pressKeys(t, m, approvalMode{}, downKey, enterKey)
	if d := <-reply; d.Approved {
		t.Error("enter on Skip approved the command")
	}
}

// The panel says where accepting sends the command.
func TestProposalNamesItsDestination(t *testing.T) {
	m := applyAll(newEventTestModel(t), agent.Done{Proposal: "kill 4121"})
	for widget, want := range map[bool]string{false: "Copy this command?", true: "Put this command on your prompt?"} {
		m.shellWidget = widget
		if got := ansi.Strip(commandProposalMode{}.renderInputRow(m, 80)); !strings.Contains(got, want) {
			t.Errorf("shellWidget = %v: panel lacks %q:\n%s", widget, want, got)
		}
	}
}

// The command prompts move with the same keys as every other list.
func TestCommandPromptsMoveWithJAndK(t *testing.T) {
	m := settled(applyAll(newScreen(t, stateThinking), agent.Done{Proposal: "ls"}))
	if m = update(t, m, key('j', "j"), key('j', "j"), key('k', "k")); m.proposal.at != 1 {
		t.Errorf("proposal: at %d after j j k, want 1", m.proposal.at)
	}
	a := update(t, newScreen(t, stateApproval), key('j', "j"))
	if a.pending.choice != 1 {
		t.Errorf("approval: on %d after j, want 1", a.pending.choice)
	}
	if a = update(t, a, key('k', "k")); a.pending.choice != 0 {
		t.Errorf("approval: on %d after k, want 0", a.pending.choice)
	}
}
