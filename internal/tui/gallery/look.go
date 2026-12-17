package gallery

import (
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
)

// look is one visual language for every part: how a panel is framed, how a
// list, a choice of actions, a text field and a slider are drawn, and how
// key hints read. Parts never draw chrome themselves, so switching the look
// changes all of them at once and nothing else.
type look int

const (
	lookEdge look = iota
	lookNumbered
	lookDialog
	lookRules
)

var looks = []look{lookEdge, lookNumbered, lookDialog, lookRules}

type lookInfo struct{ name, anchor, notes string }

func (l look) info() lookInfo {
	switch l {
	case lookEdge:
		return lookInfo{"Accent edge, filled highlight", "grown from Command C",
			"Every panel has a coloured left edge. The focused row is a filled bar with its description in a column; short choices are buttons with the key underlined."}
	case lookNumbered:
		return lookInfo{"Numbered, two lines", "grown from Command B",
			"No borders. Rows are numbered with › on the focused one and the description on a second line; short choices are numbered rows with their key in brackets."}
	case lookDialog:
		return lookInfo{"Dialog over the chat", "grown from Model F and Theme C",
			"A rounded box centred over the chat. Radio dots, descriptions in a column, bracketed buttons for short choices. Needs a layout change in termwise."}
	}
	return lookInfo{"Between rules", "grown from Pi",
		"Panels sit between full-width rules with the title in the top one. Single-line rows with → on the focused one; its description shows under the list."}
}

// overlay reports whether panels draw over the chat instead of in the input
// row.
func (l look) overlay() bool { return l == lookDialog }

// panel is what a part hands the look to frame.
type panel struct {
	title, sub string
	body       []string
	hints      []string // key, action pairs
	danger     bool
}

// item is a row in a list or an action in a choice.
type item struct {
	title   string
	desc    string
	badge   string // state after the title; one starting with ✓ draws as success
	current bool
	key     string // letter shortcut
	in      *lineInput
	ph      string // placeholder for a row you type into
}

// text is the row's title, or what has been typed for an input row. plain
// leaves out styling, for rows drawn inside a filled bar.
func (it item) text(k kit, focused, plain bool) string {
	if it.in == nil {
		return it.title
	}
	if !plain {
		return it.in.render(k, it.ph, focused)
	}
	caret := ""
	if focused {
		caret = "▌"
	}
	if it.in.value == "" {
		return caret + it.ph
	}
	return it.in.value + caret
}

func badge(k kit, b string) string {
	if strings.HasPrefix(b, "✓") {
		return k.Success.Render(b)
	}
	return k.Faint.Render(b)
}

// inner is the width panel content gets for a given panel width.
func (l look) inner(w int) int {
	switch l {
	case lookEdge:
		return min(w-2, 84) - 2
	case lookNumbered:
		return min(w-4, 84)
	case lookDialog:
		return w - 4
	}
	return w - 2
}

// rows is how many list rows fit in h lines once the frame and the list's
// own extras are counted.
func (l look) rows(h int) int {
	switch l {
	case lookDialog:
		return max(h-9, 3)
	case lookRules:
		return max(h-10, 3)
	}
	return max(h-8, 3)
}

func clip(lines []string, w int) string {
	for i, s := range lines {
		lines[i] = truncate(s, w)
	}
	return strings.Join(lines, "\n")
}

func (l look) frame(k kit, w int, p panel) string {
	in := l.inner(w)
	title := k.Bold.Render(p.title)
	edge := k.accent
	if p.danger {
		title = k.Error.Bold(true).Render(p.title)
		edge = k.errc
	}
	var sub []string
	if p.sub != "" {
		sub = []string{k.Faint.Render(p.sub)}
	}
	hints := l.hints(k, p.hints...)
	// foot is the hint line under the body, left out when there are none.
	var foot []string
	if hints != "" {
		foot = []string{"", hints}
	}
	switch l {
	case lookEdge:
		glyph := k.Accent.Render("◆ ")
		if p.danger {
			glyph = k.Error.Render("◆ ")
		}
		lines := slices.Concat([]string{glyph + title}, sub, []string{""}, p.body, foot)
		st := lipgloss.NewStyle().Border(lipgloss.ThickBorder(), false, false, false, true).
			BorderForeground(edge).PaddingLeft(1)
		return indent(st.Render(clip(lines, in)), 1)
	case lookNumbered:
		lines := slices.Concat([]string{title}, sub, []string{""}, p.body, foot)
		return indent(clip(lines, in), 2)
	case lookDialog:
		esc := k.Faint.Render("esc")
		head := title + strings.Repeat(" ", max(in-lipgloss.Width(title)-lipgloss.Width(esc), 1)) + esc
		lines := slices.Concat([]string{head}, sub, []string{""}, p.body, foot)
		border := k.border
		if p.danger {
			border = k.errc
		}
		return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border).
			Padding(0, 1).Width(w).Render(clip(lines, in))
	}
	top := k.Muted.Render("── ") + title + " " + k.Muted.Render(strings.Repeat("─", max(w-4-lipgloss.Width(p.title), 0)))
	var body []string
	for _, s := range slices.Concat(sub, []string{""}, p.body, []string{""}) {
		body = append(body, " "+s)
	}
	bottom := []string{k.rule(w)}
	if hints != "" {
		bottom = append(bottom, " "+hints)
	}
	return clip(slices.Concat([]string{top}, body, bottom), w)
}

func (l look) hints(k kit, pairs ...string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		key, act := pairs[i], pairs[i+1]
		switch l {
		case lookEdge:
			parts = append(parts, k.Key.Render(key)+" "+k.Faint.Render(act))
		case lookNumbered:
			parts = append(parts, k.Faint.Render(key+" to "+act))
		case lookDialog:
			parts = append(parts, k.Muted.Bold(true).Render(key)+" "+k.Faint.Render(act))
		default:
			parts = append(parts, k.Faint.Render(key+" "+act))
		}
	}
	sep := map[look]string{lookEdge: " · ", lookNumbered: " · ", lookDialog: "   ", lookRules: "   "}[l]
	return strings.Join(parts, k.Faint.Render(sep))
}

// list draws items, the visible window of a list of total rows starting at
// row first, with the row at index at (within items) focused.
func (l look) list(k kit, items []item, at, first, total, w int) []string {
	var out []string
	if first > 0 {
		out = append(out, k.Faint.Render("  ↑ "+strconv.Itoa(first)+" more"))
	}
	switch l {
	case lookEdge:
		out = append(out, edgeRows(k, items, at, w)...)
	case lookNumbered:
		out = append(out, numberedRows(k, items, at, first)...)
	case lookDialog:
		out = append(out, dialogRows(k, items, at, w)...)
	default:
		out = append(out, rulesRows(k, items, at)...)
	}
	if rest := total - first - len(items); rest > 0 {
		out = append(out, k.Faint.Render("  ↓ "+strconv.Itoa(rest)+" more"))
	}
	if l == lookRules && at >= 0 && at < len(items) && items[at].desc != "" {
		out = append(out, "", k.Faint.Render("  ↳ "+items[at].desc))
	}
	return out
}

// titleColumn is the width of the widest title, capped.
func titleColumn(k kit, items []item, extra func(item) string, w int) int {
	col := 0
	for _, it := range items {
		col = max(col, lipgloss.Width(it.text(k, true, true)+extra(it)))
	}
	return min(col, w/2)
}

// rightAlign puts right at the end of a line w wide, shortening left to fit.
func rightAlign(left, right string, w int) string {
	room := w - lipgloss.Width(right)
	return pad(truncate(left, room-1), room) + right
}

func edgeRows(k kit, items []item, at, w int) []string {
	col := titleColumn(k, items, func(item) string { return "" }, w)
	var out []string
	for i, it := range items {
		mark := "  "
		if it.current {
			mark = " ●"
		}
		if i == at {
			right := mark + " "
			if it.badge != "" {
				right = it.badge + right
			}
			left := " " + pad(truncate(it.text(k, true, true), col), col) + "  " + it.desc
			out = append(out, k.Bar.Render(rightAlign(left, right, w)))
			continue
		}
		right := k.Accent.Render(mark) + " "
		if it.badge != "" {
			right = badge(k, it.badge) + right
		}
		left := " " + pad(truncate(it.text(k, false, false), col), col) + "  " + k.Faint.Render(it.desc)
		out = append(out, rightAlign(left, right, w))
	}
	return out
}

func numberedRows(k kit, items []item, at, first int) []string {
	var out []string
	for i, it := range items {
		f := i == at
		num := strconv.Itoa(first+i+1) + ". "
		mark := "  "
		head := num + it.text(k, f, false)
		if f {
			mark = k.Accent.Render("› ")
			if it.in == nil {
				head = k.Accent.Render(num + it.title)
			} else {
				head = k.Accent.Render(num) + it.text(k, f, false)
			}
		}
		if it.current {
			head += k.Faint.Render(" (current)")
		}
		if it.key != "" {
			head += k.Faint.Render(" (" + it.key + ")")
		}
		if it.badge != "" {
			head += "  " + badge(k, it.badge)
		}
		out = append(out, mark+head)
		if it.desc != "" {
			out = append(out, strings.Repeat(" ", 2+len(num))+k.Faint.Render(it.desc))
		}
	}
	return out
}

func dialogRows(k kit, items []item, at, w int) []string {
	cur := func(it item) string {
		if it.current {
			return " (current)"
		}
		return ""
	}
	col := titleColumn(k, items, cur, w)
	var out []string
	for i, it := range items {
		f := i == at
		dot := k.Faint.Render("○ ")
		t := it.text(k, f, false)
		if f {
			dot = k.Accent.Render("● ")
			if it.in == nil {
				t = k.Accent.Bold(true).Render(it.title)
			}
		}
		t += k.Faint.Render(cur(it))
		out = append(out, rightAlign(dot+pad(t, col)+"  "+k.Faint.Render(it.desc), badge(k, it.badge), w))
	}
	return out
}

func rulesRows(k kit, items []item, at int) []string {
	var out []string
	for i, it := range items {
		f := i == at
		mark := "  "
		t := it.text(k, f, false)
		if f {
			mark = k.Accent.Render("→ ")
			if it.in == nil {
				t = k.Accent.Render(it.title)
			}
		}
		if it.badge != "" {
			t += "  " + badge(k, it.badge)
		}
		if it.current {
			t += " " + k.Success.Render("✓")
		}
		out = append(out, mark+t)
	}
	return out
}

// actions draws a choice among a few short actions.
func (l look) actions(k kit, items []item, at, w int) []string {
	switch l {
	case lookEdge:
		var bs []string
		for i, it := range items {
			// Each piece carries the whole style: a styled letter inside a
			// styled button would reset the fill after the letter.
			st := k.Muted
			if i == at {
				st = k.Bar
			}
			pre, letter, post := splitKey(it.title, it.key)
			bs = append(bs, st.Render("  "+pre)+st.Underline(true).Render(letter)+st.Render(post+"  "))
		}
		return []string{strings.Join(bs, " ")}
	case lookNumbered:
		return l.list(k, items, at, 0, len(items), w)
	case lookDialog:
		var bs []string
		for i, it := range items {
			if i == at {
				bs = append(bs, k.Accent.Bold(true).Render("[ "+it.title+" ]"))
			} else {
				bs = append(bs, k.Faint.Render("[ "+it.title+" ]"))
			}
		}
		return []string{strings.Join(bs, "  ")}
	}
	var bs []string
	for i, it := range items {
		if i == at {
			bs = append(bs, k.Accent.Bold(true).Render("→ "+it.title))
		} else {
			bs = append(bs, k.Faint.Render("  "+it.title))
		}
	}
	return []string{strings.Join(bs, "   ")}
}

// splitKey splits title around the first occurrence of key, ignoring case.
func splitKey(title, key string) (string, string, string) {
	i := strings.Index(strings.ToLower(title), strings.ToLower(key))
	if key == "" || i < 0 {
		return title, "", ""
	}
	return title[:i], title[i : i+len(key)], title[i+len(key):]
}

// field draws a labelled text field.
func (l look) field(k kit, label string, in lineInput, ph string, focused bool, w int) []string {
	val := in.render(k, ph, focused)
	var head []string
	if label != "" {
		head = []string{label}
	}
	switch l {
	case lookEdge:
		if head != nil {
			head[0] = k.Accent.Bold(true).Render(label)
		}
		return append(head, k.Accent.Render("› ")+val)
	case lookNumbered:
		border := k.border
		if focused {
			border = k.accent
		}
		box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border).
			Padding(0, 1).Width(min(w, 72))
		content := val
		if label != "" {
			content = k.Accent.Render(label) + "\n" + val
		}
		return strings.Split(box.Render(content), "\n")
	case lookDialog:
		if head != nil {
			head[0] = k.Faint.Render(label)
		}
		return append(head, k.Accent.Render("> ")+val, k.Muted.Render(strings.Repeat("─", min(w, 60))))
	}
	if label == "" {
		return []string{k.Accent.Render("› ") + val}
	}
	return []string{k.Faint.Render(strings.ToLower(label)+": ") + val}
}

// filter draws a one-line filter for a list, shown once something is typed.
func (l look) filter(k kit, in lineInput) string {
	switch l {
	case lookEdge:
		return k.Accent.Render("› ") + in.render(k, "", true)
	case lookNumbered:
		return k.Faint.Render("Filter: ") + in.render(k, "", true)
	case lookDialog:
		return k.Accent.Render("> ") + in.render(k, "", true)
	}
	return k.Faint.Render("filter: ") + in.render(k, "", true)
}

// slider draws a level picker moved with ←/→.
func (l look) slider(k kit, levels []string, at int) []string {
	switch l {
	case lookEdge:
		var bs []string
		for i, lv := range levels {
			st := k.Muted
			if i == at {
				st = k.Bar
			}
			bs = append(bs, st.Render(" "+lv+" "))
		}
		return []string{k.Faint.Render("faster  ") + strings.Join(bs, " ") + k.Faint.Render("  smarter")}
	case lookNumbered:
		lead := "faster   "
		line, caret := k.Faint.Render(lead), strings.Repeat(" ", len(lead))
		for i, lv := range levels {
			label := lv
			if i == at {
				line += k.Accent.Bold(true).Render(label)
				caret += k.Accent.Render(strings.Repeat("▔", len(label)))
			} else {
				line += label
				caret += strings.Repeat(" ", len(label))
			}
			if i < len(levels)-1 {
				line += "   "
				caret += "   "
			}
		}
		return []string{line + k.Faint.Render("   smarter"), caret}
	case lookDialog:
		var ps []string
		for i, lv := range levels {
			if i == at {
				ps = append(ps, k.Accent.Bold(true).Render("● "+lv))
			} else {
				ps = append(ps, k.Faint.Render("○ "+lv))
			}
		}
		return []string{k.Faint.Render("faster ") + strings.Join(ps, k.Muted.Render(" ── ")) + k.Faint.Render(" smarter")}
	}
	var dots []string
	for i := range levels {
		if i <= at {
			dots = append(dots, k.Accent.Render("▮"))
		} else {
			dots = append(dots, k.Muted.Render("▯"))
		}
	}
	return []string{strings.Join(dots, "") + "  " + k.Accent.Bold(true).Render(levels[at])}
}

// The progress states every look shares, so ✓ and ✗ mean the same thing
// everywhere.
type stateKind int

const (
	stBusy stateKind = iota
	stOK
	stErr
)

func state(k kit, s stateKind, text, spin string) string {
	switch s {
	case stBusy:
		return k.Accent.Render(spin) + " " + text
	case stOK:
		return k.Success.Render("✓ " + text)
	}
	return k.Error.Render("✗ " + text)
}

func indent(s string, n int) string {
	p := strings.Repeat(" ", n)
	return p + strings.ReplaceAll(s, "\n", "\n"+p)
}
