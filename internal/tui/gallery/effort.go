package gallery

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
)

var effortLevels = []string{"low", "medium", "high", "xhigh", "max"}

func currentEffortIndex() int {
	for i, l := range effortLevels {
		if l == fxCurrent.Effort {
			return i
		}
	}
	return 0
}

// effortSlider is Claude Code's /effort: one horizontal slider moved with
// ←/→. enter saves as default; s is this session only.
type effortSlider struct{ at int }

func newEffortSlider() variant { return effortSlider{at: currentEffortIndex()} }

func (v effortSlider) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return v, nil, nil
	}
	switch key.String() {
	case "left", "h":
		v.at = max(v.at-1, 0)
	case "right", "l":
		v.at = min(v.at+1, len(effortLevels)-1)
	case "enter":
		return v, nil, done("effort: " + effortLevels[v.at] + " (saved as default)")
	case "s":
		return v, nil, done("effort: " + effortLevels[v.at] + " (this session only)")
	case "esc":
		return v, nil, done("cancelled")
	}
	return v, nil, nil
}

func (v effortSlider) view(k kit, _, _ int) string {
	var parts []string
	for i, l := range effortLevels {
		if i == v.at {
			parts = append(parts, k.Accent.Bold(true).Render("● "+l))
		} else {
			parts = append(parts, k.Faint.Render("○ "+l))
		}
	}
	return strings.Join([]string{
		" " + k.Bold.Render("Effort") + k.Faint.Render(" for Claude Haiku 5.5"),
		"",
		"   " + k.Faint.Render("faster ") + strings.Join(parts, k.Muted.Render(" ─── ")) + k.Faint.Render(" smarter"),
		"",
		"   " + k.Faint.Italic(true).Render(effortBlurb(effortLevels[v.at])),
		"",
		" " + k.Faint.Render("←→ adjust · enter to save · s for this session only · esc to exit"),
	}, "\n")
}

// effortNumbered is Codex's reasoning-level popup: a numbered list with a
// description per level and (default)/(current) markers.
type effortNumbered struct{ c cursor }

func newEffortNumbered() variant {
	return effortNumbered{c: cursor{n: len(effortLevels), pos: currentEffortIndex()}}
}

func (v effortNumbered) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return v, nil, nil
	}
	if c, moved := navKey(v.c, key, false); moved {
		v.c = c
		return v, nil, nil
	}
	switch s := key.String(); s {
	case "enter":
		return v, nil, done("effort: " + effortLevels[v.c.pos] + " (saved as default)")
	case "s":
		return v, nil, done("effort: " + effortLevels[v.c.pos] + " (this session only)")
	case "esc":
		return v, nil, done("cancelled")
	default:
		if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= len(effortLevels) {
			return v, nil, done("effort: " + effortLevels[n-1] + " (saved as default)")
		}
	}
	return v, nil, nil
}

func (v effortNumbered) view(k kit, _, _ int) string {
	var b strings.Builder
	b.WriteString("  " + k.Bold.Render("Select Reasoning Level for Claude Haiku 5.5") + "\n\n")
	for i, l := range effortLevels {
		mark := "  "
		label := strconv.Itoa(i+1) + ". " + strings.ToUpper(l[:1]) + l[1:]
		if i == v.c.pos {
			mark = k.Accent.Render("› ")
			label = k.Accent.Render(label)
		}
		if l == "medium" {
			label += k.Faint.Render(" (default)")
		}
		if i == currentEffortIndex() {
			label += k.Faint.Render(" (current)")
		}
		b.WriteString(mark + pad(label, 32) + k.Faint.Render(effortBlurb(l)) + "\n")
	}
	b.WriteString("\n  " + k.Faint.Render("enter default · s session · esc back"))
	return b.String()
}

// effortCycle is Pi's approach: no picker at all. A key cycles the level and
// the status line shows it; the input row stays a normal prompt.
type effortCycle struct {
	at    int
	flash bool
}

func newEffortCycle() variant { return effortCycle{at: currentEffortIndex()} }

func (v effortCycle) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return v, nil, nil
	}
	switch key.String() {
	case "shift+up", "ctrl+]":
		v.at = (v.at + 1) % len(effortLevels)
		v.flash = true
	case "shift+down":
		v.at = (v.at - 1 + len(effortLevels)) % len(effortLevels)
		v.flash = true
	case "enter", "esc":
		return v, nil, done("effort: " + effortLevels[v.at])
	}
	return v, nil, nil
}

func (v effortCycle) view(k kit, _, _ int) string {
	var dots []string
	for i := range effortLevels {
		if i <= v.at {
			dots = append(dots, k.Accent.Render("▮"))
		} else {
			dots = append(dots, k.Muted.Render("▯"))
		}
	}
	line := k.Faint.Render("› ") + k.Faint.Italic(true).Render("ask anything…")
	chip := k.Faint.Render("Claude Haiku 5.5 ") + strings.Join(dots, "") + " " + k.Accent.Render(effortLevels[v.at])
	note := "  " + k.Faint.Render("shift+↑/↓ cycles effort · the meter sits next to the model name")
	if v.flash {
		note = "  " + k.Accent.Render("Effort: "+effortLevels[v.at]+" — "+effortBlurb(effortLevels[v.at]))
	}
	return line + "\n\n" + "  " + chip + "\n" + note
}
