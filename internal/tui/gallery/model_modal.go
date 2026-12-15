package gallery

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// modelModal is a centred dialog with a filter field on top and the models
// grouped under provider rules, Recently used first, after Crush's "Switch
// Model" dialog, with OpenCode's pinned detail line under the list. Picking a
// model that takes an effort level opens a second dialog for it.
type modelModal struct {
	filter lineInput
	rows   []row
	cur    int
	// second step
	picked  *fxEntry
	effortC cursor
}

const modalListH = 13

func modalHeader(p fxProvider) string { return p.Display }

func newModelModal() variant {
	v := modelModal{}
	v.rows = groupedRows("", true, modalHeader)
	v.cur = startAt(v.rows)
	return v
}

func (v modelModal) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return v, nil, nil
	}
	if v.picked != nil {
		return v.updateEffort(key)
	}
	n := len(selectable(v.rows))
	switch key.String() {
	case "esc":
		if v.filter.value != "" {
			v.filter.value = ""
			v.rows = groupedRows("", true, modalHeader)
			v.cur = startAt(v.rows)
			return v, nil, nil
		}
		return v, nil, done("cancelled")
	case "up", "ctrl+p":
		if n > 0 {
			v.cur = (v.cur - 1 + n) % n
		}
		return v, nil, nil
	case "down", "ctrl+n":
		if n > 0 {
			v.cur = (v.cur + 1) % n
		}
		return v, nil, nil
	case "enter":
		if n == 0 {
			return v, nil, nil
		}
		e := v.rows[selectable(v.rows)[v.cur]].e
		if !e.M.SupportsEffort() {
			return v, nil, done("model: " + e.key())
		}
		v.picked = &e
		v.effortC = cursor{n: len(e.M.EffortLevels)}
		for i, l := range e.M.EffortLevels {
			if l == fxCurrent.Effort {
				v.effortC.pos = i
			}
		}
		return v, nil, nil
	}
	if f, changed := v.filter.key(key); changed {
		v.filter = f
		v.rows = groupedRows(f.value, true, modalHeader)
		v.cur = 0
	}
	return v, nil, nil
}

func (v modelModal) updateEffort(key tea.KeyPressMsg) (variant, tea.Cmd, *outcome) {
	if c, moved := navKey(v.effortC, key, true); moved {
		v.effortC = c
		return v, nil, nil
	}
	switch key.String() {
	case "esc":
		v.picked = nil
	case "enter":
		return v, nil, done("model: " + v.picked.key() + " · effort " + v.picked.M.EffortLevels[v.effortC.pos])
	}
	return v, nil, nil
}

// dialogTitle is Crush's title: the name, then a hatched rule to the edge.
func dialogTitle(k kit, title string, inner int) string {
	t := k.Accent.Bold(true).Render(title) + " "
	return t + k.Accent.Render(strings.Repeat("╱", max(inner-lipgloss.Width(t), 0)))
}

func (v modelModal) view(k kit, w, h int) string {
	if v.picked != nil {
		return v.viewEffort(k, w)
	}
	inner := w - 4
	sel := selectable(v.rows)
	field := k.Accent.Render("> ") + v.filter.render(k, "Choose a model for this session", true)

	list := renderRows(v.rows, v.cur, max(min(modalListH, h-9), 3), func(r row, focused bool) string {
		if r.isHeader() {
			return sectionRule(k, r.header, inner, v.badge(r.header))
		}
		return v.line(k, r.e, focused, inner)
	})
	if list == "" {
		list = k.Faint.Render("No models match.")
	}
	detail := ""
	if len(sel) > 0 {
		e := v.rows[sel[v.cur]].e
		detail = k.Faint.Render(strings.Join(nonEmpty(priceLabel(e.M.Pricing), ctxLabel(e.M.ContextWindow)+" context", thinkingNote(e.M)), " · "))
		detail = pad("", max(inner-lipgloss.Width(detail), 0)) + detail
	}
	foot := k.hints("↑↓", "choose", "enter", "confirm", "esc", "close")
	return k.box(w, strings.Join([]string{
		dialogTitle(k, "Switch Model", inner), "", field, "", list, "", detail, foot,
	}, "\n"))
}

func (modelModal) badge(header string) string {
	if header == "Recent" {
		return ""
	}
	return "✓ Configured"
}

// sectionRule draws " Name ──────── badge".
func sectionRule(k kit, name string, w int, badge string) string {
	if name == "Recent" {
		name = "Recently used"
	}
	left := k.Section.Render(name) + " "
	right := ""
	if badge != "" {
		right = " " + k.Success.Render(badge)
	}
	fill := w - lipgloss.Width(left) - lipgloss.Width(right)
	return left + k.Muted.Render(strings.Repeat("─", max(fill, 0))) + right
}

func (modelModal) line(k kit, e fxEntry, focused bool, w int) string {
	name := e.M.Name
	right := ""
	if e.current() {
		right = "current"
	}
	gap := max(w-2-lipgloss.Width(name)-lipgloss.Width(right)-1, 1)
	if focused {
		return k.Bar.Render(pad(" "+name+strings.Repeat(" ", gap)+right+" ", w))
	}
	return " " + name + strings.Repeat(" ", gap) + k.Accent.Render(right)
}

func (v modelModal) viewEffort(k kit, w int) string {
	inner := w - 4
	var lines []string
	lines = append(lines, dialogTitle(k, "Select Reasoning Effort", inner), "",
		k.Faint.Render("for "+v.picked.M.Name), "")
	for i, l := range v.picked.M.EffortLevels {
		right := ""
		if l == fxCurrent.Effort {
			right = "current"
		}
		label := " " + l + "  " + effortBlurb(l)
		gap := max(inner-lipgloss.Width(label)-lipgloss.Width(right)-1, 1)
		if i == v.effortC.pos {
			lines = append(lines, k.Bar.Render(pad(label+strings.Repeat(" ", gap)+right+" ", inner)))
			continue
		}
		lines = append(lines, " "+l+"  "+k.Faint.Render(effortBlurb(l))+strings.Repeat(" ", gap)+k.Accent.Render(right))
	}
	lines = append(lines, "", k.hints("↑↓", "choose", "enter", "confirm", "esc", "back"))
	return k.box(w, strings.Join(lines, "\n"))
}
