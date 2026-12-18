package configui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/theme"
	"github.com/matteo-psnt/termwise/internal/tui/look"
)

type themePickerModel struct {
	styles    configStyles
	hasDarkBg bool
	cursor    int
	prev      string // original theme name, restored on cancel

	result    string
	done      bool
	cancelled bool
}

func newThemePicker(current string, hasDarkBg bool, styles configStyles) themePickerModel {
	return themePickerModel{
		styles:    styles,
		hasDarkBg: hasDarkBg,
		cursor:    themeIndex(current),
		prev:      theme.Normalize(current),
	}
}

// PreviewName returns the theme name currently under the cursor.
func (m themePickerModel) PreviewName() string {
	palettes := theme.All()
	if m.cursor >= 0 && m.cursor < len(palettes) {
		return palettes[m.cursor].Name
	}
	return m.prev
}

func (themePickerModel) Init() tea.Cmd { return nil }

func (m themePickerModel) Update(msg tea.Msg) (themePickerModel, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	palettes := theme.All()
	n := len(palettes)
	from, to := look.Window(m.cursor, n, listRows)
	switch numberKey(key.String(), &m.cursor, n, from, to) {
	case "esc", "b":
		m.cancelled = true
		m.done = true
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
			m.styles = newStylesForTheme(m.hasDarkBg, palettes[m.cursor].Name)
		}
	case "down", "j":
		if m.cursor < len(palettes)-1 {
			m.cursor++
			m.styles = newStylesForTheme(m.hasDarkBg, palettes[m.cursor].Name)
		}
	case "enter", " ":
		m.result = palettes[m.cursor].Name
		m.done = true
	}
	return m, nil
}

func (m themePickerModel) View() string {
	s := m.styles.look
	palettes := theme.All()
	items := make([]look.Item, len(palettes))
	for i, p := range palettes {
		items[i] = look.Item{Title: p.Label, Swatch: s.Swatches(p), Current: p.Name == m.prev}
	}
	from, to := look.Window(m.cursor, len(items), listRows)
	return s.Panel(look.Panel{Title: "Theme", Body: s.List(items[from:to], m.cursor-from, from, len(items))}, panelWidth)
}

func themeIndex(name string) int {
	name = theme.Normalize(name)
	for i, p := range theme.All() {
		if p.Name == name {
			return i
		}
	}
	return 0
}
