package configui

import (
	tea "charm.land/bubbletea/v2"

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

// page shows a screen, drawn by render for the terminal's width, full screen
// at the top left, the way the chat's pickers sit under the conversation.
func page(render func(w int) string, width int) tea.View {
	if width == 0 { // not reported yet
		width = look.MaxWidth
	}
	v := tea.NewView("\n" + render(width))
	v.AltScreen = true
	return v
}

// listRows is how many rows a scrolling list shows.
const listRows = 12
