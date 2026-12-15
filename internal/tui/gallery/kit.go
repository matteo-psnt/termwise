// Package gallery is a throwaway showcase of alternative designs for
// termwise's pickers and setup screens. Every variant runs on fixture data:
// nothing here reads keys, calls a provider or writes config.
package gallery

import (
	"image/color"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"charm.land/lipgloss/v2"

	"github.com/matteo-psnt/termwise/internal/theme"
)

// kit is the set of styles every variant draws with, built from a real
// termwise palette so the variants follow /theme.
type kit struct {
	dark bool
	pal  theme.Palette

	accent, muted, border, success, errc color.Color

	Accent  lipgloss.Style
	Bold    lipgloss.Style
	Muted   lipgloss.Style
	Faint   lipgloss.Style
	Success lipgloss.Style
	Error   lipgloss.Style
	Key     lipgloss.Style // a key in a hint line
	Bar     lipgloss.Style // reverse-video selection bar
	Section lipgloss.Style // group header
}

func newKit(dark bool, themeName string) kit {
	pal := theme.Get(themeName)
	ld := lipgloss.LightDark(dark)
	res := func(c theme.Color) color.Color { return ld(lipgloss.Color(c.Light), lipgloss.Color(c.Dark)) }
	k := kit{
		dark:    dark,
		pal:     pal,
		accent:  res(pal.Accent),
		muted:   res(pal.Muted),
		border:  res(pal.Border),
		success: res(pal.Success),
		errc:    res(pal.Error),
	}
	k.Accent = lipgloss.NewStyle().Foreground(k.accent)
	k.Bold = lipgloss.NewStyle().Bold(true)
	k.Muted = lipgloss.NewStyle().Foreground(k.muted)
	k.Faint = lipgloss.NewStyle().Faint(true)
	k.Success = lipgloss.NewStyle().Foreground(k.success)
	k.Error = lipgloss.NewStyle().Foreground(k.errc)
	k.Key = lipgloss.NewStyle().Foreground(k.accent).Bold(true)
	bg := lipgloss.Color("#FFFFFF")
	if dark {
		bg = lipgloss.Color("#1A1B26")
	}
	k.Bar = lipgloss.NewStyle().Background(k.accent).Foreground(bg).Bold(true)
	k.Section = lipgloss.NewStyle().Foreground(k.muted).Bold(true)
	return k
}

// box is a rounded bordered panel, the shape the modal variants use.
func (k kit) box(width int, body string) string {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(k.border).
		Padding(0, 1).
		Width(width).
		Render(body)
}

// hints renders "key desc · key desc" pairs.
func (k kit) hints(pairs ...string) string {
	parts := make([]string, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, k.Key.Render(pairs[i])+" "+k.Faint.Render(pairs[i+1]))
	}
	return strings.Join(parts, k.Faint.Render(" · "))
}

// pad right-pads s to width w by display width.
func pad(s string, w int) string {
	if d := w - lipgloss.Width(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return s
}

// truncate shortens s, which may carry styling, to w display cells.
func truncate(s string, w int) string { return ansi.Truncate(s, w, "…") }

// fit shrinks a cursor's window to at most h rows.
func fit(c cursor, h int) cursor {
	if c.height > 0 {
		c.height = max(min(c.height, h), 3)
	}
	return c.scroll()
}

// rule is a horizontal line of width w.
func (k kit) rule(w int) string {
	return k.Muted.Render(strings.Repeat("─", max(w, 0)))
}
