package gallery

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// modelShort is Gemini CLI's two-tier model dialog adapted to termwise: a
// bordered box with a short numbered list first (recent models, plus each
// provider's recommended model) and "Choose another model…" behind it for the
// full list. ● marks the focused row; a footer line toggles whether the
// choice is remembered.
type modelShort struct {
	short    []fxEntry
	full     []fxEntry
	inFull   bool
	c        cursor
	remember bool
}

func newModelShort() variant {
	v := modelShort{remember: true, full: fxConfiguredModels()}
	seen := map[string]bool{}
	for _, key := range fxRecent {
		if e, ok := fxFind(key); ok && !seen[key] {
			seen[key] = true
			v.short = append(v.short, e)
		}
	}
	v.c = cursor{n: len(v.short) + 1}
	return v
}

func (v modelShort) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return v, nil, nil
	}
	if c, moved := navKey(v.c, key, true); moved {
		v.c = c
		return v, nil, nil
	}
	switch s := key.String(); s {
	case "esc":
		if v.inFull {
			v.inFull = false
			v.c = cursor{n: len(v.short) + 1, pos: len(v.short)}
			return v, nil, nil
		}
		return v, nil, done("cancelled")
	case "tab", "ctrl+o":
		v.remember = !v.remember
	case "enter":
		return v.choose(v.c.pos)
	default:
		if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= min(9, v.c.n) {
			return v.choose(n - 1)
		}
	}
	return v, nil, nil
}

func (v modelShort) choose(i int) (variant, tea.Cmd, *outcome) {
	where := " (this session)"
	if v.remember {
		where = " (remembered)"
	}
	if v.inFull {
		return v, nil, done("model: " + v.full[i].key() + where)
	}
	if i == len(v.short) {
		v.inFull = true
		v.c = cursor{n: len(v.full), height: 10}
		return v, nil, nil
	}
	return v, nil, done("model: " + v.short[i].key() + where)
}

func (v modelShort) view(k kit, w, h int) string {
	inner := w - 4
	var lines []string
	lines = append(lines, k.Bold.Render("Select Model"), "")
	if v.inFull {
		lines = append(lines, v.fullRows(k, inner, h-11)...)
	} else {
		lines = append(lines, v.shortRows(k, inner)...)
	}
	lines = append(lines, "",
		k.Faint.Render("Remember model for future sessions: ")+k.Accent.Render(strconv.FormatBool(v.remember))+k.Faint.Render(" (Press ctrl+o to toggle)"),
		k.Faint.Render("> To switch provider from the shell, run tw config use <provider>."),
		"",
		k.Faint.Render("(Press Esc to "+map[bool]string{true: "go back", false: "close"}[v.inFull]+")"))
	return k.box(w, strings.Join(lines, "\n"))
}

func (modelShort) radio(k kit, n int, focused bool, title, desc string, w int) []string {
	dot := "  "
	if focused {
		dot = k.Accent.Render("● ")
	}
	num := k.Faint.Render(pad(strconv.Itoa(n)+".", 3))
	if n > 9 {
		num = "   "
	}
	if focused {
		title = k.Accent.Bold(true).Render(title)
	}
	out := []string{dot + num + " " + title}
	if desc != "" {
		out = append(out, "      "+k.Faint.Render(truncate(desc, w-6)))
	}
	return out
}

func (v modelShort) shortRows(k kit, w int) []string {
	var lines []string
	for i, e := range v.short {
		title := e.M.Name
		if e.current() {
			title += " (current)"
		}
		desc := e.P.Display + " · " + strings.Join(nonEmpty(ctxLabel(e.M.ContextWindow)+" context", priceLabel(e.M.Pricing)), " · ")
		lines = append(lines, v.radio(k, i+1, i == v.c.pos, title, desc, w)...)
	}
	n := len(v.short)
	lines = append(lines, v.radio(k, n+1, v.c.pos == n, "Choose another model…",
		strconv.Itoa(len(v.full))+" models from "+strconv.Itoa(configuredCount())+" providers", w)...)
	return lines
}

func (v modelShort) fullRows(k kit, w, h int) []string {
	c := fit(v.c, h)
	from, to := c.window()
	var lines []string
	if from > 0 {
		lines = append(lines, k.Faint.Render("▲"))
	}
	for i := from; i < to; i++ {
		e := v.full[i]
		title := e.M.Name + k.Faint.Render("  "+e.P.Display)
		if e.current() {
			title += k.Faint.Render(" (current)")
		}
		lines = append(lines, v.radio(k, i+1, i == v.c.pos, title, "", w)...)
	}
	if to < c.n {
		lines = append(lines, k.Faint.Render("▼"))
	}
	return lines
}

func configuredCount() int {
	n := 0
	for _, p := range fxProviders() {
		if p.configured() {
			n++
		}
	}
	return n
}
