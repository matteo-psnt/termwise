package agentui

import (
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/keybinding"
)

// handleKey handles all keyboard input based on current state.
func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// The quit keys leave without accepting: a pending proposal must not
	// replace the line the user had typed. Only the accept key hands it on.
	if msg.String() == "ctrl+c" {
		m.clearShellCommand()
		return m.quit()
	}
	if m.closeKey != "" && !m.capturingKey() {
		if zsh, ok := keybinding.KeyMsgToZsh(msg.Key()); ok && zsh == m.closeKey {
			m.clearShellCommand()
			return m.quit()
		}
	}

	// When the help overlay is visible, any non-quit key closes it without further action.
	// This prevents keystrokes from silently reaching hidden inputs (e.g. the textinput).
	if m.showHelp {
		m.showHelp = false
		return m, nil
	}

	if cmd, held := m.holdKey(msg); held {
		return m, cmd
	}

	if msg.String() == "?" && !m.typing() {
		m.showHelp = true
		return m, nil
	}

	if md := modeFor(m.state); md != nil {
		return md.handleKey(m, msg)
	}
	return m, nil
}

// typing reports whether a printable key is text rather than a command. The
// prompt counts once something is in it: ? at an empty one asks for help.
func (m Model) typing() bool {
	switch m.state {
	case stateIdle, stateThinking, stateJudging:
		return m.input.Value() != ""
	case stateCommandProposalEdit, stateHistSearch:
		return true
	case stateCommandProposal:
		return m.proposal.telling
	case stateAskPicker:
		return m.pending.picker != nil && m.pending.picker.onOther()
	case stateSlashPicker:
		return m.slashPicker != nil && m.slashPicker.list.Filtering()
	case stateConfigEditor:
		p := m.configEditor.valuePicker
		return m.capturingKey() || p != nil && p.list.Filtering()
	}
	return false
}

// handlePaste puts pasted text in the field on screen. With none there it is
// dropped: the prompt is hidden, and the text would turn up in it later.
func (m Model) handlePaste(msg tea.PasteMsg) (tea.Model, tea.Cmd) {
	if m.showHelp {
		m.showHelp = false
		return m, nil
	}
	// The fields other than the prompt are one line.
	line := strings.Join(strings.FieldsFunc(msg.Content, unicode.IsControl), " ")
	switch m.state {
	case stateIdle, stateThinking, stateJudging, stateCommandProposalEdit:
		m.cancelHistoryNav()
		return m.updateInputAndResetCompletions(msg)
	case stateHistSearch:
		m.setHistQuery(m.histSearch.query + line)
	case stateCommandProposal:
		if m.proposal.telling {
			m.proposal.reason += line
		}
	case stateAskPicker:
		if p := m.pending.picker; p != nil {
			p.typeAnswer(line)
		}
	case stateSlashPicker:
		if p := m.slashPicker; p != nil && p.list.Filtering() {
			before := p.focused()
			p.list.Type(line, p.rowTexts())
			return m.previewFocused(before), nil
		}
	case stateConfigEditor:
		if p := m.configEditor.valuePicker; p != nil && p.list.Filtering() {
			before := p.focused()
			p.list.Type(line, p.rowTexts())
			return m.previewValue(before), nil
		}
	}
	return m, nil
}
