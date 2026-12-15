package gallery

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/matteo-psnt/termwise/internal/theme"
)

// previewer is a variant that wants the whole gallery drawn in a theme while
// it is open.
type previewer interface{ previewTheme() string }

// themeToday is the current /theme picker, which already previews the theme
// under the cursor.
type themeToday struct{ todayList }

func newThemeToday() variant {
	names := theme.Names()
	cur := max(slices.Index(names, currentTheme), 0)
	v := todayList{title: "Theme", subtitle: "Color scheme for the interface.", labels: names, what: "theme", current: cur}
	v.c = cursor{n: len(names), pos: cur}
	return themeToday{v}
}

func (v themeToday) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	nv, cmd, out := v.todayList.update(msg)
	return themeToday{nv.(todayList)}, cmd, out
}

func (v themeToday) previewTheme() string { return v.labels[v.c.pos] }

// themeSplit is Gemini's and Codex's theme dialog: the list on the left and
// a sample of termwise drawn in the focused theme on the right, stacked when
// the terminal is narrow. The rest of the screen keeps the current theme.
type themeSplit struct{ c cursor }

func newThemeSplit() variant {
	return themeSplit{c: cursor{n: len(theme.Names()), pos: max(slices.Index(theme.Names(), currentTheme), 0)}}
}

func (v themeSplit) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return v, nil, nil
	}
	if c, moved := navKey(v.c, key, true); moved {
		v.c = c
		return v, nil, nil
	}
	switch s := key.String(); s {
	case "enter":
		return v, nil, done("theme: " + theme.Names()[v.c.pos])
	case "esc":
		return v, nil, done("cancelled")
	default:
		if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= v.c.n {
			v.c.pos = n - 1
		}
	}
	return v, nil, nil
}

func (v themeSplit) view(k kit, w, _ int) string {
	names := theme.Names()
	var list []string
	list = append(list, k.Bold.Render("> Select Theme"), "")
	for i, n := range names {
		dot := "  "
		label := strconv.Itoa(i+1) + ". " + theme.Get(n).Label
		if i == v.c.pos {
			dot = k.Accent.Render("● ")
			label = k.Accent.Render(label)
		}
		if n == currentTheme {
			label += k.Faint.Render(" (current)")
		}
		list = append(list, dot+label)
	}
	left := strings.Join(list, "\n")
	pk := newKit(k.dark, names[v.c.pos])
	sample := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(pk.border).Padding(0, 1).
		Render(sampleChat(pk, 40))
	right := k.Bold.Render("Preview") + "\n" + sample
	var body string
	if w >= 78 {
		body = lipgloss.JoinHorizontal(lipgloss.Top, lipgloss.NewStyle().Width(30).Render(left), right)
	} else {
		body = left + "\n\n" + right
	}
	foot := k.Faint.Render("(Use Enter to select, Esc to close)")
	return k.box(w, body+"\n\n"+foot)
}

// sampleChat is a few lines of termwise drawn with k.
func sampleChat(k kit, w int) string {
	cmd := commandBox(k, "suggested command", "$ kill 4121", w)
	return strings.Join([]string{
		k.Faint.Render("› ") + "what's on port 3000?",
		k.Accent.Render("⏺ ") + "bash" + k.Faint.Render("(lsof -iTCP:3000)"),
		k.Accent.Render("◆ ") + "A Node process, pid 4121.",
		cmd,
		k.Error.Render("✗ permission denied") + k.Faint.Render(" · ") + k.Success.Render("✓ done"),
		k.Faint.Render("~/termwise · ") + k.Accent.Render("Haiku 5.5 [med]"),
	}, "\n")
}

// themeLive is Crush's and OpenCode's theme dialog: a searchable list, and
// the whole screen redraws in the focused theme; esc puts the old one back.
type themeLive struct {
	search lineInput
	names  []string
	c      cursor
}

func newThemeLive() variant {
	v := themeLive{}
	return v.refilter()
}

func (v themeLive) refilter() themeLive {
	v.names = nil
	for _, n := range theme.Names() {
		if fuzzy(n+" "+theme.Get(n).Label, v.search.value) {
			v.names = append(v.names, n)
		}
	}
	v.c = cursor{n: len(v.names)}
	if v.search.value == "" {
		v.c.pos = max(slices.Index(v.names, currentTheme), 0)
	}
	return v
}

func (v themeLive) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return v, nil, nil
	}
	if c, moved := navKey(v.c, key, true); moved {
		v.c = c
		return v, nil, nil
	}
	switch key.String() {
	case "enter":
		if len(v.names) > 0 {
			return v, nil, done("theme: " + v.names[v.c.pos])
		}
	case "esc":
		return v, nil, done("cancelled, theme restored")
	default:
		if s, changed := v.search.key(key); changed {
			v.search = s
			return v.refilter(), nil, nil
		}
	}
	return v, nil, nil
}

func (v themeLive) previewTheme() string {
	if len(v.names) == 0 {
		return ""
	}
	return v.names[v.c.pos]
}

func (v themeLive) view(k kit, w, _ int) string {
	w = min(w, 50)
	inner := w - 4
	head := v.search.render(k, "Search themes", true)
	esc := k.Faint.Render("esc")
	head += strings.Repeat(" ", max(inner-lipgloss.Width(head)-lipgloss.Width(esc), 1)) + esc
	lines := []string{head, ""}
	for i, n := range v.names {
		label := theme.Get(n).Label
		mark := ""
		if n == currentTheme {
			mark = "●"
		}
		row := " " + label + strings.Repeat(" ", max(inner-2-lipgloss.Width(label)-lipgloss.Width(mark), 1)) + mark + " "
		if i == v.c.pos {
			lines = append(lines, k.Bar.Render(pad(row, inner)))
		} else {
			lines = append(lines, " "+label+strings.Repeat(" ", max(inner-2-lipgloss.Width(label)-lipgloss.Width(mark), 1))+k.Accent.Render(mark))
		}
	}
	if len(v.names) == 0 {
		lines = append(lines, k.Faint.Render("No themes match."))
	}
	lines = append(lines, "", k.Faint.Render("The screen previews the theme · esc restores"))
	return k.box(w, strings.Join(lines, "\n"))
}
