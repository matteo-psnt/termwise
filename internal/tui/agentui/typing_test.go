package agentui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"

	"github.com/matteo-psnt/termwise/internal/agent"
	"github.com/matteo-psnt/termwise/internal/config"
	"github.com/matteo-psnt/termwise/internal/theme"
	"github.com/matteo-psnt/termwise/internal/tui/look"
)

// newScreen is a model as it stands on an 80x30 terminal, in the given state.
func newScreen(t *testing.T, state tuiState) Model {
	t.Helper()
	m := newEventTestModel(t)
	m.state = state
	m.hist.idx = -1
	m.input.ShowLineNumbers = false
	m.input.SetHeight(1)
	m.input.Focus()
	return update(t, m, tea.WindowSizeMsg{Width: 80, Height: 30})
}

// update sends messages through the program's own entry point.
func update(t *testing.T, m Model, msgs ...tea.Msg) Model {
	t.Helper()
	for _, msg := range msgs {
		next, _ := m.Update(msg)
		m = next.(Model)
	}
	return m
}

// settled skips the moment a prompt that just opened ignores keys.
func settled(m Model) Model {
	m.typeahead.holdUntil = time.Time{}
	return m
}

func askScreen(t *testing.T) Model {
	m := applyAll(newScreen(t, stateThinking), agent.Ask{ID: "1", Question: "which?", Options: []string{"a", "b"}})
	return update(t, settled(m), downKey, downKey)
}

func whyNotScreen(t *testing.T) Model {
	m := applyAll(newScreen(t, stateThinking), agent.Done{Proposal: "kill 4121"})
	return update(t, settled(m), key('d', "d"))
}

func pickerFilterScreen(t *testing.T) Model {
	m := newScreen(t, stateSlashPicker)
	p := newSlashPicker("/model", "Model", "", letters(), "aa")
	m.slashPicker = &p
	return update(t, m, key('/', "/"))
}

func configFilterScreen(t *testing.T) Model {
	m := newScreen(t, stateIdle).openConfigEditor()
	def, ok := config.FindSetting("theme")
	if !ok {
		t.Fatal("no theme setting")
	}
	return update(t, openConfigValuePicker(m, def), key('/', "/"))
}

// filterText reads the filter off the picker's first line.
func filterText(p *slashPicker) string {
	view := ansi.Strip(p.list.View(newRenderer(true, theme.Get(""), 80).look, p.rowTexts(), func(int) look.Item { return look.Item{} })[0])
	return strings.TrimSuffix(strings.TrimPrefix(view, "Filter: "), "▌")
}

// textFields is every place text can be typed, and where the text ends up.
var textFields = map[string]struct {
	open func(t *testing.T) Model
	text func(Model) string
}{
	"prompt": {
		func(t *testing.T) Model { return newScreen(t, stateIdle) },
		func(m Model) string { return m.input.Value() },
	},
	"prompt during a turn": {
		func(t *testing.T) Model { return newScreen(t, stateThinking) },
		func(m Model) string { return m.input.Value() },
	},
	"prompt while judging": {
		func(t *testing.T) Model { return newScreen(t, stateJudging) },
		func(m Model) string { return m.input.Value() },
	},
	"command edit": {
		func(t *testing.T) Model { return newScreen(t, stateCommandProposalEdit) },
		func(m Model) string { return m.input.Value() },
	},
	"why not": {whyNotScreen, func(m Model) string { return m.proposal.reason }},
	"ask":     {askScreen, func(m Model) string { return m.pending.picker.otherText }},
	"history search": {
		func(t *testing.T) Model { return newScreen(t, stateHistSearch) },
		func(m Model) string { return m.histSearch.query },
	},
	"picker filter": {pickerFilterScreen, func(m Model) string { return filterText(m.slashPicker) }},
	"config filter": {configFilterScreen, func(m Model) string { return filterText(m.configEditor.valuePicker) }},
}

func TestQuestionMarkIsTypedIntoTextFields(t *testing.T) {
	for name, f := range textFields {
		m := update(t, f.open(t), key('x', "x"), key('?', "?"), key('y', "y"))
		if got := f.text(m); got != "x?y" || m.showHelp {
			t.Errorf("%s: text = %q, help = %v; want the ? typed", name, got, m.showHelp)
		}
	}
}

// ? is still the help key where a key is a command, and at an empty prompt.
func TestQuestionMarkOpensHelpOutsideTextFields(t *testing.T) {
	ask := askScreen(t)
	ask.pending.picker.cursor = 0
	for name, m := range map[string]Model{
		"empty prompt":               newScreen(t, stateIdle),
		"empty prompt during a turn": newScreen(t, stateThinking),
		"proposal":                   applyAll(newScreen(t, stateThinking), agent.Done{Proposal: "ls"}),
		"approval":                   newScreen(t, stateApproval),
		"ask, on an option":          ask,
	} {
		if m = update(t, settled(m), key('?', "?")); !m.showHelp {
			t.Errorf("%s: ? did not open help", name)
		}
	}
}

// Pasted text goes to the field on screen. Text that spells a key ("esc") is
// still text, and the one-line fields take a multi-line paste as one line.
func TestPasteGoesToTheOpenField(t *testing.T) {
	for name, f := range textFields {
		m := update(t, f.open(t), tea.PasteMsg{Content: "esc"})
		if got := f.text(m); got != "esc" {
			t.Errorf("%s: text = %q after a paste, want it there", name, got)
		}
	}
	for _, name := range []string{"why not", "ask", "history search", "picker filter", "config filter"} {
		f := textFields[name]
		m := update(t, f.open(t), tea.PasteMsg{Content: "one  two\r\nthree\n"})
		if got := f.text(m); got != "one  two three" {
			t.Errorf("%s: text = %q, want one line", name, got)
		}
		if name != "history search" && m.input.Value() != "" {
			t.Errorf("%s: the paste also reached the prompt: %q", name, m.input.Value())
		}
	}
}

// Pasting on one of the ask tool's options starts your own answer, as typing
// there does.
func TestPasteOnAnAskOptionStartsYourOwnAnswer(t *testing.T) {
	m := askScreen(t)
	m.pending.picker.cursor = 0
	m = update(t, m, tea.PasteMsg{Content: "neither"})
	if p := m.pending.picker; !p.onOther() || p.otherText != "neither" {
		t.Errorf("cursor = %d, text = %q", p.cursor, p.otherText)
	}
}

// With no field on screen a paste must not turn up in the prompt later.
func TestPasteWithoutAFieldIsDropped(t *testing.T) {
	help := newScreen(t, stateIdle)
	help.showHelp = true
	for name, m := range map[string]Model{
		"proposal": applyAll(newScreen(t, stateThinking), agent.Done{Proposal: "ls"}),
		"approval": newScreen(t, stateApproval),
		"help":     help,
	} {
		if m = update(t, m, tea.PasteMsg{Content: "lost"}); m.input.Value() != "" {
			t.Errorf("%s: the paste reached the hidden prompt", name)
		}
	}
}
