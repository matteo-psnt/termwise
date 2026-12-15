package gallery

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// todayList reproduces termwise's current slash picker (/model, /effort,
// /theme) so the alternatives can be compared against it.
type todayList struct {
	title, subtitle string
	labels, details []string
	current         int
	c               cursor
	what            string
}

func (v todayList) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return v, nil, nil
	}
	switch key.String() {
	case "up", "k", "ctrl+p":
		v.c = v.c.move(-1)
	case "down", "j", "ctrl+n":
		v.c = v.c.move(+1)
	case "enter":
		return v, nil, done(v.what + ": " + v.labels[v.c.pos])
	case "esc":
		return v, nil, done("cancelled")
	}
	return v, nil, nil
}

func (v todayList) view(k kit, _, _ int) string {
	var b strings.Builder
	b.WriteString(k.Accent.Render(" "+v.title) + "\n")
	b.WriteString(k.Faint.Render("  "+v.subtitle) + "\n\n")
	labelW := 0
	for _, l := range v.labels {
		labelW = max(labelW, len([]rune(l))+3)
	}
	for i, l := range v.labels {
		if i == v.current {
			l += "  ✔"
		}
		line := pad(l, labelW)
		if i == v.c.pos {
			line = "❯ " + line
			if v.details != nil {
				line += "   " + v.details[i]
			}
			b.WriteString(k.Accent.Render(line) + "\n")
			continue
		}
		line = "  " + line
		if v.details != nil {
			line += "   " + k.Faint.Render(v.details[i])
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("\n" + k.Faint.Render("  ↑/↓ navigate · ↵ select · esc cancel"))
	return b.String()
}

func newTodayModel() variant {
	v := todayList{title: "Active model", subtitle: "Switch the model used for this session.", what: "model"}
	for _, e := range fxConfiguredModels() {
		if e.current() {
			v.current = len(v.labels)
		}
		v.labels = append(v.labels, e.M.Name)
		v.details = append(v.details, e.P.Name)
	}
	v.c = cursor{pos: v.current, n: len(v.labels)}
	return v
}

func newTodayEffort() variant {
	levels := []string{"low", "medium", "high", "xhigh", "max"}
	v := todayList{title: "Reasoning effort", subtitle: "How much the model thinks before responding.", labels: levels, current: 1, what: "effort"}
	v.c = cursor{pos: 1, n: len(levels)}
	return v
}
