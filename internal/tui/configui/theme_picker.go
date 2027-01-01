package configui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/theme"
	"github.com/matteo-psnt/termwise/internal/tui/list"
	"github.com/matteo-psnt/termwise/internal/tui/look"
)

type themePickerModel struct {
	styles    configStyles
	hasDarkBg bool
	list      list.List
	prev      string // original theme name, restored on cancel

	result    string
	done      bool
	cancelled bool
}

func newThemePicker(current string, hasDarkBg bool, styles configStyles) themePickerModel {
	return themePickerModel{
		styles:    styles,
		hasDarkBg: hasDarkBg,
		list:      themeList(current),
		prev:      theme.Normalize(current),
	}
}

// PreviewName returns the theme name currently under the cursor.
func (m themePickerModel) PreviewName() string { return theme.All()[m.list.At].Name }

func (themePickerModel) Init() tea.Cmd { return nil }

func (m themePickerModel) Update(msg tea.Msg) (themePickerModel, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	switch m.list.Key(key, themeLabels()) {
	case list.Back:
		m.cancelled = true
		m.done = true
	case list.Choose:
		m.result = m.PreviewName()
		m.done = true
	default:
		m.styles = newStylesForTheme(m.hasDarkBg, m.PreviewName())
	}
	return m, nil
}

func (m themePickerModel) View(w int) string {
	s := m.styles.look
	return s.Panel(look.Panel{Title: "Theme", Body: viewThemes(s, m.list, m.prev), Hints: m.list.Hints(themeLabels())}, w)
}

// themeList is the list of themes with the cursor on name.
func themeList(name string) list.List {
	name = theme.Normalize(name)
	at := slices.IndexFunc(theme.All(), func(p theme.Palette) bool { return p.Name == name })
	return list.List{At: max(at, 0), Height: listRows}
}

func themeLabels() []string {
	var out []string
	for _, p := range theme.All() {
		out = append(out, p.Label)
	}
	return out
}

// viewThemes draws the themes with their colors as swatches, marking current.
func viewThemes(s look.Styles, l list.List, current string) []string {
	all := theme.All()
	return l.View(s, themeLabels(), func(i int) look.Item {
		return look.Item{Title: all[i].Label, Swatch: s.Swatches(all[i]), Current: all[i].Name == current}
	})
}
