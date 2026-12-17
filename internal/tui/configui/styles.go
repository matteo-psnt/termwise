package configui

import (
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
