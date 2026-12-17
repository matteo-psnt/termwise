// Package look draws termwise's pickers, prompts and setup screens in one
// visual language: borderless panels, numbered rows with › on the selected
// one and a description on a second line, and a single hint line. agentui
// and configui draw through it so every screen looks the same.
package look

import (
	"image/color"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/matteo-psnt/termwise/internal/theme"
)

// Styles are the colours of one theme on one background.
type Styles struct {
	dark                 bool
	accent, border, errc color.Color

	Accent  lipgloss.Style
	Bold    lipgloss.Style
	Faint   lipgloss.Style
	Success lipgloss.Style
	Error   lipgloss.Style
}

// New resolves a palette for a dark or light background.
func New(dark bool, p theme.Palette) Styles {
	ld := lipgloss.LightDark(dark)
	res := func(c theme.Color) color.Color { return ld(lipgloss.Color(c.Light), lipgloss.Color(c.Dark)) }
	s := Styles{dark: dark, accent: res(p.Accent), border: res(p.Border), errc: res(p.Error)}
	s.Accent = lipgloss.NewStyle().Foreground(s.accent)
	s.Bold = lipgloss.NewStyle().Bold(true)
	s.Faint = lipgloss.NewStyle().Faint(true)
	s.Success = lipgloss.NewStyle().Foreground(res(p.Success))
	s.Error = lipgloss.NewStyle().Foreground(s.errc)
	return s
}

// Swatches shows a palette as four dots: the first four different colours
// among its accent, success, error, keyword, link, type and number, on this
// background.
func (s Styles) Swatches(p theme.Palette) string {
	seen := map[string]bool{}
	dots := make([]string, 0, 4)
	for _, c := range []theme.Color{p.Accent, p.Success, p.Error, p.Syntax.Keyword, p.Markdown.Link, p.Syntax.Type, p.Syntax.Number} {
		v := c.Light
		if s.dark {
			v = c.Dark
		}
		if seen[v] || len(dots) == 4 {
			continue
		}
		seen[v] = true
		dots = append(dots, lipgloss.NewStyle().Foreground(lipgloss.Color(v)).Render("●"))
	}
	return strings.Join(dots, " ")
}

// Panel is a titled block: a title, an optional subtitle, the body and a
// hint line. Danger draws the title in the error colour.
type Panel struct {
	Title  string
	Sub    string
	Body   []string
	Hints  []string // key, action pairs
	Danger bool
}

// MaxWidth caps how wide a panel's content gets on wide terminals.
const MaxWidth = 84

// Inner is the content width of a panel drawn in w columns.
func Inner(w int) int { return max(min(w-4, MaxWidth), 10) }

// Panel draws p in w columns, indented by two. A panel without a title is
// just its body and hints.
func (s Styles) Panel(p Panel, w int) string {
	var lines []string
	if p.Title != "" {
		title := s.Bold.Render(p.Title)
		if p.Danger {
			title = s.Error.Bold(true).Render(p.Title)
		}
		lines = append(lines, title)
		if p.Sub != "" {
			lines = append(lines, s.Prose(p.Sub, w)...)
		}
		lines = append(lines, "")
	}
	for _, b := range p.Body {
		lines = append(lines, strings.Split(b, "\n")...)
	}
	if h := s.Hints(p.Hints...); h != "" {
		lines = append(lines, "", h)
	}
	in := Inner(w)
	for i, l := range lines {
		if l != "" {
			lines[i] = "  " + ansi.Truncate(l, in, "…")
		}
	}
	return strings.Join(lines, "\n")
}

// Prose wraps a sentence in faint to fit a panel of width w, where a body
// line would be cut short.
func (s Styles) Prose(text string, w int) []string {
	return strings.Split(s.Faint.Render(ansi.Wordwrap(text, Inner(w), "")), "\n")
}

// Hints renders "key to action · key to action".
func (s Styles) Hints(pairs ...string) string {
	if len(pairs) < 2 {
		return ""
	}
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, pairs[i]+" to "+pairs[i+1])
	}
	return s.Faint.Render(strings.Join(parts, " · "))
}

// Item is a row in a list.
type Item struct {
	Title   string
	Desc    string // second line
	Badge   string // after the title; one starting with ✓ draws as success
	Swatch  string // drawn as given right after the title, e.g. Styles.Swatches
	Current bool   // marks the row as the setting in use
	Key     string // letter shortcut, shown in brackets
	// Input, when set, is a text field drawn in place of the title (see
	// Styles.Input).
	Input string
	// Check draws a checkbox before the title, for lists that pick several.
	Check   bool
	Checked bool
}

// List draws items, the visible part of a list of total rows starting at
// row first, with items[at] selected. Rows are numbered from first+1.
func (s Styles) List(items []Item, at, first, total int) []string {
	var out []string
	if first > 0 {
		out = append(out, s.Faint.Render("  ↑ "+strconv.Itoa(first)+" more"))
	}
	for i, it := range items {
		sel := i == at
		num := strconv.Itoa(first+i+1) + ". "
		mark := "  "
		box := ""
		if it.Check {
			box = "[ ] "
			if it.Checked {
				box = "[x] "
			}
		}
		head := num + box + it.Title
		if it.Input != "" {
			head = num + box + it.Input
		}
		if sel {
			mark = s.Accent.Render("› ")
			if it.Input != "" {
				head = s.Accent.Render(num+box) + it.Input
			} else {
				head = s.Accent.Render(num + box + it.Title)
			}
		}
		if it.Swatch != "" {
			head += "  " + it.Swatch
		}
		if it.Current {
			head += s.Faint.Render(" (current)")
		}
		if it.Key != "" {
			head += s.Faint.Render(" (" + it.Key + ")")
		}
		if it.Badge != "" {
			head += "  " + s.badge(it.Badge)
		}
		out = append(out, mark+head)
		if it.Desc != "" {
			out = append(out, strings.Repeat(" ", 2+len(num)+len(box))+s.Faint.Render(it.Desc))
		}
	}
	if rest := total - first - len(items); rest > 0 {
		out = append(out, s.Faint.Render("  ↓ "+strconv.Itoa(rest)+" more"))
	}
	return out
}

func (s Styles) badge(b string) string {
	if strings.HasPrefix(b, "✓") {
		return s.Success.Render(b)
	}
	return s.Faint.Render(b)
}

// Input renders a field's text: the value with a caret when focused, or the
// placeholder when empty.
func (s Styles) Input(value, placeholder string, focused bool) string {
	caret := ""
	if focused {
		caret = s.Accent.Render("▌")
	}
	if value == "" {
		return caret + s.Faint.Italic(true).Render(placeholder)
	}
	return value + caret
}

// Field draws a text field in a rounded box with an optional label inside,
// w columns wide at most. input is the field's text from Input, or a
// textinput's View.
func (s Styles) Field(label, input string, focused bool, w int) []string {
	border := s.border
	if focused {
		border = s.accent
	}
	content := input
	if label != "" {
		content = s.Accent.Render(label) + "\n" + input
	}
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border).
		Padding(0, 1).Width(min(w, 72))
	return strings.Split(box.Render(content), "\n")
}

// Slider draws levels in a row between "faster" and "smarter" with a line
// under the selected one.
func (s Styles) Slider(levels []string, at int) []string {
	const lead, gap = "faster   ", "   "
	line, under := s.Faint.Render(lead), strings.Repeat(" ", len(lead))
	for i, lv := range levels {
		w := lipgloss.Width(lv)
		if i == at {
			line += s.Accent.Bold(true).Render(lv)
			under += s.Accent.Render(strings.Repeat("▔", w))
		} else {
			line += lv
			under += strings.Repeat(" ", w)
		}
		if i < len(levels)-1 {
			line += gap
			under += gap
		}
	}
	return []string{line + s.Faint.Render(gap+"smarter"), under}
}

// StateKind is a step's progress.
type StateKind int

const (
	Busy StateKind = iota
	OK
	Failed
)

// State draws a progress line: spin then text while busy, ✓ or ✗ after.
func (s Styles) State(k StateKind, text, spin string) string {
	switch k {
	case Busy:
		return s.Accent.Render(spin) + " " + text
	case OK:
		return s.Success.Render("✓ " + text)
	}
	return s.Error.Render("✗ " + text)
}

// Window returns the range [from, to) of a list of n rows to show in height
// rows so that pos is visible, keeping it near the middle.
func Window(pos, n, height int) (int, int) {
	if height <= 0 || n <= height {
		return 0, n
	}
	from := min(max(pos-height/2, 0), n-height)
	return from, from + height
}
