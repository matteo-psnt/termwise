package configui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/tui/look"
)

type enumPickerModel struct {
	styles  configStyles
	label   string
	current string
	options []string
	cursor  int

	result    string
	done      bool
	cancelled bool
}

func newEnumPicker(label, current string, options []string, styles configStyles) enumPickerModel {
	cursor := 0
	for i, opt := range options {
		if opt == current {
			cursor = i
			break
		}
	}
	return enumPickerModel{
		styles:  styles,
		label:   label,
		current: current,
		options: options,
		cursor:  cursor,
	}
}

func (enumPickerModel) Init() tea.Cmd { return nil }

func (m enumPickerModel) Update(msg tea.Msg) (enumPickerModel, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	n := len(m.options)
	switch numberKey(key.String(), &m.cursor, n, 0, n) {
	case "esc", "b":
		m.cancelled = true
		m.done = true
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(m.options)-1 {
			m.cursor++
		}
	case "enter", " ":
		m.result = m.options[m.cursor]
		m.done = true
	}
	return m, nil
}

func (m enumPickerModel) View() string {
	s := m.styles.look
	items := make([]look.Item, len(m.options))
	for i, opt := range m.options {
		items[i] = look.Item{Title: opt, Current: opt == m.current}
	}
	return s.Panel(look.Panel{Title: m.label, Body: s.List(items, m.cursor, 0, len(items))}, panelWidth)
}
