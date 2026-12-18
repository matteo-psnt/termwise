package configui

import (
	"cmp"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/charmbracelet/x/ansi"

	"github.com/matteo-psnt/termwise/internal/config"
	"github.com/matteo-psnt/termwise/internal/tui/look"
)

func (m editorModel) View() tea.View {
	return page(m.renderInner(), m.width)
}

func (m editorModel) renderInner() string {
	switch {
	case m.modelPicker != nil:
		return m.modelPicker.View()
	case m.authEditor != nil:
		return m.authEditor.View()
	case m.keybinding != nil:
		return m.keybinding.View()
	case m.themePicker != nil:
		return m.themePicker.View()
	case m.enumPicker != nil:
		return m.enumPicker.View()
	case m.addWizard != nil:
		return m.addWizard.renderInner()
	default:
		return m.renderNormal()
	}
}

// labelWidth lines up the values of a provider's rows and of the settings.
const labelWidth = 16

func (m editorModel) renderNormal() string {
	s := m.styles.look
	var lines []string
	for i, row := range m.rows {
		sel := i == m.cursor
		mark := "  "
		if sel {
			mark = s.Accent.Render("› ")
		}
		line := func(text string) {
			if sel {
				text = s.Accent.Render(stripStyle(text))
			}
			lines = append(lines, mark+text)
		}
		value := func(label, val string) {
			line(s.Faint.Render(pad(label, labelWidth)) + val)
		}
		switch row.kind {
		case rowSectionHeader:
			if i > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, s.Bold.Render(row.label))
		case rowProvHeader:
			text := providerDisplay(row.provider)
			if row.provider == m.cfg.SelectedProvider {
				// The active provider's connection check, kept out of the
				// selection colour so its result stays readable.
				lines = append(lines, mark+map[bool]string{true: s.Accent.Render(text), false: text}[sel]+" "+m.connIndicator()+s.Faint.Render(" active"))
				continue
			}
			line(text)
		case rowProvModel:
			value("  Model", cmp.Or(m.cfg.Providers[row.provider].Model, "none"))
		case rowProvEffort:
			value("  Effort", displayEffort(m.cfg.Providers[row.provider].Effort))
		case rowProvAuth:
			value("  Auth", describeAuth(row.provider, m.cfg.Providers[row.provider]))
		case rowAddProvider:
			line(s.Faint.Render("+ Add provider"))
		case rowSetting:
			def := config.Settings[row.settingIdx]
			value(def.Label, displayValue(def, m.cfg))
		}
	}
	p := look.Panel{Title: "Settings", Body: lines}
	if m.cursor < len(m.rows) {
		row := m.rows[m.cursor]
		if row.desc != "" {
			p.Body = append(append(p.Body, ""), s.Prose(row.desc, panelWidth)...)
		}
		p.Hints = []string{"enter", row.hint, "esc", "undo changes", "q", "save and quit"}
		if row.kind == rowProvHeader && row.provider == m.cfg.SelectedProvider {
			p.Hints = p.Hints[2:]
		}
	}
	p.Title = "termwise config"
	return s.Panel(p, panelWidth)
}

func pad(s string, w int) string {
	if d := w - lipgloss.Width(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return s
}

func stripStyle(s string) string { return ansi.Strip(s) }
