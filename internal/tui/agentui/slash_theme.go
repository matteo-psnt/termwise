package agentui

import (
	"strings"

	"github.com/matteo-psnt/termwise/internal/tui/look"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/config"
	"github.com/matteo-psnt/termwise/internal/theme"
)

func themeArgOptions(_ Model) []string { return theme.Names() }

// themeOptions lists the themes with their colours as swatches.
func themeOptions(s look.Styles) []slashOption {
	all := theme.All()
	out := make([]slashOption, 0, len(all))
	for _, p := range all {
		out = append(out, slashOption{Label: p.Label, Value: p.Name, Swatch: s.Swatches(p)})
	}
	return out
}

// runTheme opens the theme picker, or applies a named theme directly.
//
// Theme is the most visible setting there is, and it sits behind /config
// alongside everything else — so people reach for /theme, which used to fall
// through to the model as an ordinary prompt.
func runTheme(m Model, args []string) (tea.Model, tea.Cmd) {
	if len(args) == 0 {
		p := newSlashPicker("/theme", "Theme", "", themeOptions(m.renderer.look), m.themeName)
		p.filterable = true
		return m.openSlashPicker(p)
	}
	name := theme.Normalize(args[0])
	if !theme.IsValid(name) {
		m.appendThreadEntries(ErrorEntry{
			Content: "Unknown theme '" + args[0] + "' — valid: " + strings.Join(theme.Names(), ", "),
		})
		m.refreshViewport()
		return m, nil
	}
	m = previewTheme(m, name)
	if m.saveConfig(func(cfg *config.FileConfig) { cfg.Settings.Theme = name }) {
		m.appendThreadEntries(SystemEntry{Content: "Theme set to " + name + "."})
	}
	m.refreshViewport()
	return m, nil
}

// previewTheme applies a theme in memory only, so moving the picker cursor
// repaints the whole interface live and cancelling puts the old one back.
func previewTheme(m Model, value string) Model {
	if name := theme.Normalize(value); theme.IsValid(name) {
		m.applyTheme(name)
	}
	return m
}
