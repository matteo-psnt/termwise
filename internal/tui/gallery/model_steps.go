package gallery

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/matteo-psnt/termwise/internal/catalog"
)

// modelSteps is Codex's inline, numbered two-step picker: choose a model,
// then its reasoning level; enter saves as default and s applies to this
// session only. Codex has one provider, so ←/→ switching between providers
// is termwise's addition.
type modelSteps struct {
	provs []fxProvider
	pi    int
	c     cursor
	// effort step
	picked  *fxEntry
	effortC cursor
}

func newModelSteps() variant {
	v := modelSteps{}
	for _, p := range fxProviders() {
		if p.configured() {
			v.provs = append(v.provs, p)
		}
	}
	v.c = cursor{height: 9}
	for i, p := range v.provs {
		if p.Name == fxCurrent.Provider {
			v.pi = i
		}
	}
	return v.resetList()
}

func (v modelSteps) resetList() modelSteps {
	ms := v.provs[v.pi].Models
	v.c = cursor{height: 9, n: len(ms)}
	for i, m := range ms {
		if (fxEntry{P: v.provs[v.pi], M: m}).current() {
			v.c.pos = i
		}
	}
	v.c = v.c.scroll()
	return v
}

func (v modelSteps) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return v, nil, nil
	}
	if v.picked != nil {
		return v.updateEffort(key)
	}
	if c, moved := navKey(v.c, key, false); moved {
		v.c = c
		return v, nil, nil
	}
	switch s := key.String(); s {
	case "left", "right":
		d := map[string]int{"left": -1, "right": 1}[s]
		v.pi = (v.pi + d + len(v.provs)) % len(v.provs)
		return v.resetList(), nil, nil
	case "esc":
		return v, nil, done("cancelled")
	case "enter":
		return v.choose(v.c.pos)
	default:
		if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= min(9, v.c.n) {
			return v.choose(n - 1)
		}
	}
	return v, nil, nil
}

func (v modelSteps) choose(i int) (variant, tea.Cmd, *outcome) {
	e := fxEntry{P: v.provs[v.pi], M: v.provs[v.pi].Models[i]}
	if !e.M.SupportsEffort() {
		return v, nil, done("model: " + e.key())
	}
	v.picked = &e
	levels := e.M.EffortLevels
	v.effortC = cursor{n: len(levels)}
	for j, l := range levels {
		if l == e.M.DefaultEffort {
			v.effortC.pos = j
		}
	}
	return v, nil, nil
}

func (v modelSteps) updateEffort(key tea.KeyPressMsg) (variant, tea.Cmd, *outcome) {
	if c, moved := navKey(v.effortC, key, false); moved {
		v.effortC = c
		return v, nil, nil
	}
	levels := v.picked.M.EffortLevels
	switch s := key.String(); s {
	case "esc":
		v.picked = nil
	case "enter":
		return v, nil, done("model: " + v.picked.key() + " · effort " + levels[v.effortC.pos] + " (saved as default)")
	case "s":
		return v, nil, done("model: " + v.picked.key() + " · effort " + levels[v.effortC.pos] + " (this session only)")
	default:
		if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= len(levels) {
			return v, nil, done("model: " + v.picked.key() + " · effort " + levels[n-1])
		}
	}
	return v, nil, nil
}

func (v modelSteps) view(k kit, w, h int) string {
	if v.picked != nil {
		return v.viewEffort(k)
	}
	var b strings.Builder
	b.WriteString(" " + k.Bold.Render("Select Model and Effort") + "\n")
	b.WriteString(" " + v.providerTabs(k) + "\n\n")
	ms := v.provs[v.pi].Models
	c := fit(v.c, h-7)
	from, to := c.window()
	if from > 0 {
		b.WriteString(k.Faint.Render(" ↑") + "\n")
	}
	for i := from; i < to; i++ {
		e := fxEntry{P: v.provs[v.pi], M: ms[i]}
		b.WriteString(v.modelLine(k, e, i+1, i == v.c.pos, w) + "\n")
	}
	if to < c.n {
		b.WriteString(k.Faint.Render(" ↓") + "\n")
	}
	b.WriteString("\n " + k.Faint.Render("←→ provider · enter select · esc back"))
	return b.String()
}

func (v modelSteps) providerTabs(k kit) string {
	var parts []string
	for i, p := range v.provs {
		if i == v.pi {
			parts = append(parts, k.Accent.Bold(true).Render("‹ "+p.Display+" ›"))
		} else {
			parts = append(parts, k.Faint.Render(p.Display))
		}
	}
	return strings.Join(parts, "  ")
}

func (modelSteps) modelLine(k kit, e fxEntry, n int, focused bool, w int) string {
	mark := "  "
	if focused {
		mark = k.Accent.Render("› ")
	}
	name := e.M.Name
	if e.current() {
		name += k.Faint.Render(" (current)")
	}
	desc := strings.Join(nonEmpty(ctxLabel(e.M.ContextWindow)+" context", priceLabel(e.M.Pricing), thinkingNote(e.M)), " · ")
	num := strconv.Itoa(n) + ". "
	if n > 9 {
		num = "   "
	}
	left := mark + num + name
	if focused {
		left = mark + k.Accent.Render(num+e.M.Name)
		if e.current() {
			left += k.Faint.Render(" (current)")
		}
	}
	gap := max(34-lipgloss.Width(left), 2)
	return truncate(" "+left+strings.Repeat(" ", gap)+k.Faint.Render(desc), w)
}

func (v modelSteps) viewEffort(k kit) string {
	var b strings.Builder
	b.WriteString(" " + k.Bold.Render("Select Reasoning Level for "+v.picked.M.Name) + "\n\n")
	for i, l := range v.picked.M.EffortLevels {
		mark := "  "
		label := strconv.Itoa(i+1) + ". " + l
		if i == v.effortC.pos {
			mark = k.Accent.Render("› ")
			label = k.Accent.Render(label)
		}
		if l == v.picked.M.DefaultEffort {
			label += k.Faint.Render(" (default)")
		}
		if v.picked.current() && l == fxCurrent.Effort {
			label += k.Faint.Render(" (current)")
		}
		b.WriteString(" " + mark + pad(label, 32) + k.Faint.Render(effortBlurb(l)) + "\n")
	}
	b.WriteString("\n " + k.Faint.Render("enter default · s session · esc back"))
	return b.String()
}

func effortBlurb(l string) string {
	return map[string]string{
		"none":   "No thinking, fastest",
		"low":    "Quick answers, light reasoning",
		"medium": "Balanced speed and reasoning",
		"high":   "Thinks harder on tricky problems",
		"xhigh":  "Extra-long reasoning, slower",
		"max":    "Deepest reasoning, slowest and priciest",
	}[l]
}

func thinkingNote(m catalog.Model) string {
	if m.SupportsEffort() {
		return "reasoning"
	}
	return ""
}

func nonEmpty(ss ...string) []string {
	var out []string
	for _, s := range ss {
		if strings.TrimSpace(s) != "" && s != " context" {
			out = append(out, s)
		}
	}
	return out
}
