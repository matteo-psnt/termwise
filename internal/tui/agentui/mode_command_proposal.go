package agentui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/tty"
	"github.com/matteo-psnt/termwise/internal/tui/list"
	"github.com/matteo-psnt/termwise/internal/tui/look"
)

// commandProposalMode is active when the agent has proposed a final shell
// command and is waiting for the user to accept, edit or dismiss it.
// Dismissing asks why; a reason goes back to the agent as the next message.
type commandProposalMode struct{}

// proposalState is the proposal screen's cursor and its "Why not?" step.
type proposalState struct {
	draft   string // the message being typed, set aside while editing the command
	at      int
	telling bool
	reason  string
}

var proposalActions = []look.Item{
	{Title: "Accept", Key: "a"},
	{Title: "Edit", Key: "e"},
	{Title: "Dismiss", Key: "d"},
}

var commandProposalKeys = append(keymap{
	{keys: []string{"a", "y", "1"}, label: "a", desc: "accept the command", run: Model.quit},
	{keys: []string{"e", "2"}, label: "e", desc: "edit the command", run: Model.editCommandProposal},
	{keys: []string{"d", "n", "esc", "3"}, label: "d", desc: "dismiss", run: Model.askWhyNot},
}, scrollKeys...)

func (commandProposalMode) handleKey(m Model, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.proposal.telling {
		return m.whyNotKey(msg)
	}
	if d := list.StepAcross(msg.String()); d != 0 {
		m.proposal.at = min(max(m.proposal.at+d, 0), len(proposalActions)-1)
		return m, nil
	}
	if msg.String() == "enter" {
		return commandProposalKeys[m.proposal.at].run(m)
	}
	newM, cmd, _ := commandProposalKeys.handle(m, msg)
	return newM, cmd
}

// askWhyNot moves to the "Why not?" step of dismissing.
func (m Model) askWhyNot() (tea.Model, tea.Cmd) {
	m.proposal.telling = true
	return m, nil
}

func (m Model) whyNotKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.proposal = proposalState{}
		return m.dismissCommandProposal()
	case "enter":
		reason := strings.TrimSpace(m.proposal.reason)
		m.proposal = proposalState{}
		if reason == "" {
			return m.dismissCommandProposal()
		}
		m.state = stateIdle
		return m.submitMessage(reason)
	case "backspace":
		if r := []rune(m.proposal.reason); len(r) > 0 {
			m.proposal.reason = string(r[:len(r)-1])
		}
	case "space":
		m.proposal.reason += " "
	default:
		if msg.Text != "" {
			m.proposal.reason += msg.Text
		}
	}
	return m, nil
}

func (commandProposalMode) renderInputRow(m Model, vpW int) string {
	s := m.renderer.look
	if m.proposal.telling {
		return s.Panel(look.Panel{
			Title:  "Why not?",
			Danger: true,
			Body:   s.Field("", s.Input(m.proposal.reason, "optional", true), true, look.Inner(vpW)),
			Hints:  []string{"enter", "send", "esc", "skip"},
		}, vpW)
	}
	body := append(m.commandLines(m.shellCommand, look.Inner(vpW)), "")
	body = append(body, s.List(proposalActions, m.proposal.at, 0, len(proposalActions))...)
	title := "Copy this command?"
	if m.shellWidget {
		title = "Put this command on your prompt?"
	}
	return s.Panel(look.Panel{Title: title, Body: body}, vpW)
}

// commandLines shows a command as "$ command", wrapped to w.
func (m Model) commandLines(cmd string, w int) []string {
	s := m.renderer.look
	var out []string
	for i, raw := range strings.Split(tty.VisibleControls(cmd), "\n") {
		for j, seg := range wrapToWidth(raw, max(w-2, 1)) {
			lead := "  "
			if i == 0 && j == 0 {
				lead = s.Faint.Render("$ ")
			}
			out = append(out, lead+s.Bold.Render(seg))
		}
	}
	return out
}

func (commandProposalMode) helpBindings(_ Model) []binding {
	return commandProposalKeys.help()
}

func (m *Model) setShellCommand(content string) {
	m.shellCommand = strings.TrimSpace(content)
}

func (m *Model) clearShellCommand() {
	m.shellCommand = ""
}

func (m Model) exitShellCommand() string {
	return m.shellCommand
}

func (m Model) dismissCommandProposal() (tea.Model, tea.Cmd) {
	m.clearShellCommand()
	m.state = stateIdle
	m.refreshViewport()
	return m, m.startSuggestion()
}
