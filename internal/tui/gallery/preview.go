package gallery

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// renderPreview draws a mock termwise screen of height h: a short chat, the
// input area and the status line. Inline variants take the input area's
// place, the way /model's picker does today; overlay variants draw a box over
// the chat.
func (m Model) renderPreview(h int) string {
	k := m.k
	w := m.w
	s := m.specs[m.idx]
	sep := k.Muted.Render(strings.Repeat("─", w))
	status := m.statusLine()

	if s.overlay {
		input := k.Faint.Render("› ") + k.Faint.Italic(true).Render("ask anything…")
		chatH := max(h-4, 1)
		screen := strings.Join([]string{fitBottom(m.chat(), chatH), sep, input, sep, status}, "\n")
		box := m.cur.view(k, min(w-4, 76), h-2)
		return overlay(screen, box, w, h)
	}

	body := m.cur.view(k, w, h-3)
	bodyH := lipgloss.Height(body)
	chatH := max(h-bodyH-3, 0)
	parts := []string{}
	if chatH > 0 {
		parts = append(parts, fitBottom(m.chat(), chatH))
	}
	parts = append(parts, sep, body, sep, status)
	return fill(fitBottom(strings.Join(parts, "\n"), h), w)
}

// overlay centres box over screen.
func overlay(screen, box string, w, h int) string {
	bw, bh := lipgloss.Width(box), lipgloss.Height(box)
	x := max((w-bw)/2, 0)
	y := max((h-bh)/2-1, 0)
	c := lipgloss.NewCanvas(w, h)
	c.Compose(lipgloss.NewCompositor(
		lipgloss.NewLayer(screen),
		lipgloss.NewLayer(box).X(x).Y(y).Z(1),
	))
	return c.Render()
}

// fill pads every line to w so a shorter frame paints over a longer one.
func fill(s string, w int) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = pad(l, w)
	}
	return strings.Join(lines, "\n")
}

// fitBottom keeps the last h lines of s, padding the top with blank lines.
func fitBottom(s string, h int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > h {
		lines = lines[len(lines)-h:]
	}
	for len(lines) < h {
		lines = append([]string{""}, lines...)
	}
	return strings.Join(lines, "\n")
}

func (m Model) chat() string {
	k := m.k
	tw := k.Accent.Render("◆ ")
	tool := k.Accent.Render("⏺ ")
	lines := []string{
		k.Faint.Render("› ") + "what's listening on port 3000?",
		"",
		tool + "bash" + k.Faint.Render("(lsof -nP -iTCP:3000 -sTCP:LISTEN)"),
		k.Faint.Render("  ⎿  node    4121 matteo   23u  IPv6  TCP *:3000 (LISTEN)"),
		"",
		tw + "It's a Node process, pid 4121. Stop it with:",
		"",
		tw + "$ " + k.Bold.Render("kill 4121"),
		"",
	}
	return strings.Join(lines, "\n")
}

func (m Model) statusLine() string {
	k := m.k
	dot := k.Faint.Render(" · ")
	model := "Claude Haiku 5.5 [" + effortShort(fxCurrent.Effort) + "]"
	return k.Faint.Render(" ~/Projects/termwise") + dot + k.Accent.Render(model) + dot + k.Faint.Render("12,480 tok")
}
