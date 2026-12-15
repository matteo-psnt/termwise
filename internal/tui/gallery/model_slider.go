package gallery

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// modelSlider is Claude Code's /model: an inline numbered list with a
// description column and an effort slider under it that ←/→ moves for the
// focused model. enter switches and saves as default; s is this session only.
type modelSlider struct {
	list   []fxEntry
	c      cursor
	effort map[string]int // per model key, index into its levels
}

func newModelSlider() variant {
	v := modelSlider{list: fxConfiguredModels(), effort: map[string]int{}}
	v.c = cursor{n: len(v.list), height: 8}
	for i, e := range v.list {
		if e.current() {
			v.c.pos = i
		}
	}
	v.c = v.c.scroll()
	return v
}

func (v modelSlider) levelIndex(e fxEntry) int {
	if i, ok := v.effort[e.key()]; ok {
		return i
	}
	want := e.M.DefaultEffort
	if e.current() {
		want = fxCurrent.Effort
	}
	for i, l := range e.M.EffortLevels {
		if l == want {
			return i
		}
	}
	return 0
}

func (v modelSlider) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return v, nil, nil
	}
	if c, moved := navKey(v.c, key, false); moved {
		v.c = c
		return v, nil, nil
	}
	e := v.list[v.c.pos]
	switch s := key.String(); s {
	case "left", "right":
		if n := len(e.M.EffortLevels); n > 0 {
			d := map[string]int{"left": -1, "right": 1}[s]
			v.effort = cloneMap(v.effort)
			v.effort[e.key()] = min(max(v.levelIndex(e)+d, 0), n-1)
		}
	case "esc":
		return v, nil, done("cancelled")
	case "enter", "s":
		where := " (saved as default)"
		if s == "s" {
			where = " (this session only)"
		}
		return v, nil, done("model: " + e.key() + v.effortSuffix(e) + where)
	default:
		if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= min(9, len(v.list)) {
			v.c.pos = n - 1
			v.c = v.c.scroll()
		}
	}
	return v, nil, nil
}

func (v modelSlider) effortSuffix(e fxEntry) string {
	if !e.M.SupportsEffort() {
		return ""
	}
	return " · effort " + e.M.EffortLevels[v.levelIndex(e)]
}

func cloneMap(m map[string]int) map[string]int {
	out := make(map[string]int, len(m)+1)
	for k, v := range m {
		out[k] = v
	}
	return out
}

func (v modelSlider) view(k kit, w, h int) string {
	var b strings.Builder
	b.WriteString(" " + k.Bold.Render("Select model") + "\n")
	b.WriteString(" " + k.Faint.Render("Switch between models. Applies to this session and future ones unless you press s.") + "\n\n")
	from, to := fit(v.c, h-10).window()
	for i := from; i < to; i++ {
		b.WriteString(v.line(k, v.list[i], i+1, i == v.c.pos, w) + "\n")
	}
	b.WriteString(k.Faint.Render("   "+strconv.Itoa(v.c.pos+1)+" of "+strconv.Itoa(len(v.list))) + "\n\n")
	b.WriteString(v.slider(k, v.list[v.c.pos]) + "\n\n")
	b.WriteString(" " + k.Faint.Render("enter to confirm · s for this session only · ←→ effort · esc to exit"))
	return b.String()
}

func (modelSlider) line(k kit, e fxEntry, n int, focused bool, w int) string {
	mark := "  "
	if focused {
		mark = k.Accent.Render("❯ ")
	}
	num := strconv.Itoa(n) + ". "
	if n > 9 {
		num = "   "
	}
	name := e.M.Name
	if focused {
		name = k.Accent.Render(name)
	}
	check := ""
	if e.current() {
		check = k.Success.Render(" ✔")
	}
	left := " " + mark + num + name + check
	desc := strings.Join(nonEmpty(e.P.Display, ctxLabel(e.M.ContextWindow)+" context", priceLabel(e.M.Pricing)), " · ")
	gap := max(36-lipgloss.Width(left), 2)
	return truncate(left+strings.Repeat(" ", gap)+k.Faint.Render(desc), w)
}

// slider draws "Effort  low ── ● medium ── high ── xhigh ── max".
func (v modelSlider) slider(k kit, e fxEntry) string {
	if !e.M.SupportsEffort() {
		return " " + k.Faint.Render("Effort  not adjustable for this model")
	}
	at := v.levelIndex(e)
	var parts []string
	for i, l := range e.M.EffortLevels {
		if i == at {
			parts = append(parts, k.Accent.Bold(true).Render("● "+l))
		} else {
			parts = append(parts, k.Faint.Render(l))
		}
	}
	return " " + k.Bold.Render("Effort") + "  " + k.Faint.Render("← ") +
		strings.Join(parts, k.Muted.Render(" ── ")) + k.Faint.Render(" →") +
		"\n   " + k.Faint.Italic(true).Render("        "+effortBlurb(e.M.EffortLevels[at]))
}
