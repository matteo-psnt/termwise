package agentui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/tui/look"
)

// commandProposalEditMode is active while the user is editing the model's
// proposed shell command before accepting it. Enter commits the edited value
// to m.shellCommand and accepts; Esc reverts to the proposal screen.
type commandProposalEditMode struct{}

var commandProposalEditKeys = keymap{
	{keys: []string{"enter"}, label: "↵", desc: "accept command", run: Model.acceptCommandEdit},
	{keys: []string{"esc"}, label: "esc", desc: "back", run: Model.cancelCommandEdit},
}

func (commandProposalEditMode) handleKey(m Model, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if newM, cmd, ok := commandProposalEditKeys.handle(m, msg); ok {
		return newM, cmd
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

// acceptCommandEdit commits the edited input as the shell command and accepts.
func (m Model) acceptCommandEdit() (tea.Model, tea.Cmd) {
	edited := strings.TrimSpace(m.input.Value())
	m.input.SetValue("")
	if edited != "" {
		m.setShellCommand(edited)
	}
	return m.quit()
}

// cancelCommandEdit discards the edit and returns to the proposal screen.
func (m Model) cancelCommandEdit() (tea.Model, tea.Cmd) {
	m.input.SetValue(m.proposal.draft)
	m.state = stateCommandProposal
	return m, nil
}

func (commandProposalEditMode) renderInputRow(m Model, vpW int) string {
	s := m.renderer.look
	// Draw a copy sized to fit after the "$ ", trimming the textarea's
	// padding; wrapped lines sit under the command, not the "$".
	input := m.input
	input.SetWidth(look.Inner(vpW) - 2)
	lines := strings.Split(input.View(), "\n")
	for i, ln := range lines {
		lead := "  "
		if i == 0 {
			lead = s.Faint.Render("$ ")
		}
		lines[i] = lead + strings.TrimRight(ln, " ")
	}
	return s.Panel(look.Panel{Title: "Edit command", Body: lines}, vpW)
}

func (commandProposalEditMode) helpBindings(_ Model) []binding {
	return commandProposalEditKeys.help()
}

// editCommandProposal loads the proposed command into the input for editing.
func (m Model) editCommandProposal() (tea.Model, tea.Cmd) {
	m.proposal.draft = m.input.Value()
	m.input.SetValue(m.shellCommand)
	m.input.CursorEnd()
	m.state = stateCommandProposalEdit
	return m, nil
}
