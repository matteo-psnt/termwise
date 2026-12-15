package gallery

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// lineInput is a one-line text field with the cursor at the end, enough for
// filters and key entry.
type lineInput struct {
	value string
	mask  bool // show • for each character
}

// key applies an editing key and reports whether it changed the value.
func (in lineInput) key(msg tea.KeyPressMsg) (lineInput, bool) {
	switch msg.String() {
	case "backspace":
		if in.value == "" {
			return in, false
		}
		r := []rune(in.value)
		in.value = string(r[:len(r)-1])
		return in, true
	case "ctrl+u":
		in.value = ""
		return in, true
	case "space":
		in.value += " "
		return in, true
	}
	if msg.Text != "" && (msg.Mod == 0 || msg.Mod == tea.ModShift) {
		in.value += msg.Text
		return in, true
	}
	return in, false
}

// render draws the field; an empty field shows placeholder.
func (in lineInput) render(k kit, placeholder string, focused bool) string {
	caret := ""
	if focused {
		caret = k.Accent.Render("▌")
	}
	if in.value == "" {
		return caret + k.Faint.Italic(true).Render(placeholder)
	}
	shown := in.value
	if in.mask {
		shown = maskKey(in.value)
	}
	return shown + caret
}

// maskKey shows a pasted key the way Crush and Codex do: a few leading
// characters, then dots.
func maskKey(v string) string {
	r := []rune(v)
	if len(r) <= 6 {
		return strings.Repeat("•", len(r))
	}
	return string(r[:6]) + strings.Repeat("•", min(len(r)-6, 40))
}
