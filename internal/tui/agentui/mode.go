package agentui

import tea "charm.land/bubbletea/v2"

// binding is one key + description pair shown in the help overlay.
type binding struct {
	key  string
	desc string
}

// mode owns key handling, input-row rendering, and the help binding list for
// one TUI screen. Modes are exclusive: exactly one is active at a time,
// selected via Model.state.
type mode interface {
	handleKey(m Model, msg tea.KeyPressMsg) (tea.Model, tea.Cmd)
	renderInputRow(m Model, vpW int) string
	helpBindings(m Model) []binding
}

// Compile-time assertions that each concrete mode satisfies the interface.
var (
	_ mode = idleMode{}
	_ mode = thinkingMode{}
	_ mode = approvalMode{}
	_ mode = commandProposalMode{}
	_ mode = commandProposalEditMode{}
	_ mode = askPickerMode{}
	_ mode = slashPickerMode{}
	_ mode = configEditorMode{}
	_ mode = histSearchMode{}
)

// modes maps each TUI state to the mode that owns key handling for it.
// Lookups return nil for unknown states (defensive — every defined state
// has an entry).
var modes = map[tuiState]mode{
	stateIdle:                idleMode{},
	stateThinking:            thinkingMode{},
	stateJudging:             thinkingMode{},
	stateApproval:            approvalMode{},
	stateCommandProposal:     commandProposalMode{},
	stateCommandProposalEdit: commandProposalEditMode{},
	stateAskPicker:           askPickerMode{},
	stateSlashPicker:         slashPickerMode{},
	stateConfigEditor:        configEditorMode{},
	stateHistSearch:          histSearchMode{},
}

func modeFor(s tuiState) mode { return modes[s] }
