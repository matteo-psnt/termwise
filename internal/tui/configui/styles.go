package configui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/matteo-psnt/termwise/internal/theme"
	"github.com/matteo-psnt/termwise/internal/tui/look"
)

// configStyles are the styles every config screen draws with.
type configStyles struct {
	look look.Styles
}

func newStylesForTheme(hasDarkBg bool, themeName string) configStyles {
	return configStyles{look: look.New(hasDarkBg, theme.Get(themeName))}
}

// panelWidth is the width panels are laid out for; page cuts them to the
// terminal.
const panelWidth = look.MaxWidth + 4

// page shows content full screen at the top left, the way the chat's
// pickers sit under the conversation.
func page(content string, width int) tea.View {
	lines := strings.Split("\n"+content, "\n")
	if width > 0 {
		for i, l := range lines {
			lines[i] = ansi.Truncate(l, width, "…")
		}
	}
	v := tea.NewView(strings.Join(lines, "\n"))
	v.AltScreen = true
	return v
}

// listRows is how many rows a scrolling list shows.
const listRows = 12

// numberKey turns a row's number, when that row is on screen (rows from up
// to to of n), into enter on it; other keys pass through.
func numberKey(k string, cursor *int, n, from, to int) string {
	d, err := strconv.Atoi(k)
	if err != nil || d < 1 || d > min(n, 9) || d-1 < from || d-1 >= to {
		return k
	}
	*cursor = d - 1
	return "enter"
}
