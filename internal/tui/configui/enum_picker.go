package configui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/tui/list"
	"github.com/matteo-psnt/termwise/internal/tui/look"
)

type enumPickerModel struct {
	styles  configStyles
	label   string
	current string
	options []string
	list    list.List

	result    string
	done      bool
	cancelled bool
}

func newEnumPicker(label, current string, options []string, styles configStyles) enumPickerModel {
	return enumPickerModel{
		styles:  styles,
		label:   label,
		current: current,
		options: options,
		list:    list.List{At: max(slices.Index(options, current), 0)},
	}
}

func (enumPickerModel) Init() tea.Cmd { return nil }

func (m enumPickerModel) Update(msg tea.Msg) (enumPickerModel, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	switch m.list.Key(key, m.options) {
	case list.Back:
		m.cancelled = true
		m.done = true
	case list.Choose:
		m.result = m.options[m.list.At]
		m.done = true
	}
	return m, nil
}

func (m enumPickerModel) View(w int) string {
	s := m.styles.look
	body := m.list.View(s, m.options, func(i int) look.Item {
		return look.Item{Title: m.options[i], Current: m.options[i] == m.current}
	})
	return s.Panel(look.Panel{Title: m.label, Body: body, Hints: m.list.Hints(m.options)}, w)
}
