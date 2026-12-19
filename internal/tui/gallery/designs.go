package gallery

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
)

var designs = []design{
	{"A", "Today, status moved up", drawToday},
	{"B", "Codex-style", drawCodex},
	{"C", "Claude Code-style", drawClaude},
	{"D", "Rail", drawRail},
	{"E", "Blend", drawBlend},
}

// ── A: today's look, with the working line above the input box ──────────

func drawToday(k kit, s screen, w, h int) string {
	head := " " + k.acc(k.bold("termwise")) + " " + k.rule(w-10)
	top := []string{head}
	if s == start {
		top = append(top, "  "+k.dim("Ready. Ask anything, or type / for commands."))
	} else {
		top = append(top, "› "+fxUser)
		think := fxThinking
		if s == working {
			think = k.thinkingSoFar()
		}
		top = append(top, indent(wrap(k.dim(think), w-4), k.dim("✻ "), "  ")...)
		tools := fxTools
		if s == working {
			tools = fxTools[:1]
		}
		for _, t := range tools {
			top = append(top, k.acc("⏺ ")+t.name+k.dim("("+t.arg+")"))
			top = append(top, indent(t.out[:min(2, len(t.out))], k.dim("  ⎿  "), "     ")...)
			if t.more > 0 {
				top = append(top, k.dim(fmt.Sprintf("     … %d more lines", t.more)))
			}
		}
		if s == done {
			top = append(top, indent(k.markdown(fxAnswer, w-8), k.acc("◆ "), "  ")...)
		}
	}
	var bottom []string
	if s == working {
		bottom = append(bottom,
			k.dim("  queued › "+fxQueued),
			" "+k.acc(k.spin())+"  "+fxThinkTitle+k.dim(fmt.Sprintf("  %ds · esc to stop", k.secs())))
	}
	bottom = append(bottom, k.rule(w), " "+k.acc("›")+" ", k.rule(w),
		k.dim(" termwise · "+fxModel+" ["+fxEffort+"] · "+fxTokens+" tok"))
	return frame(top, bottom, w, h)
}

// ── B: Codex — shaded user turns, • rows, reasoning only in the status ──

func drawCodex(k kit, s screen, w, h int) string {
	var top []string
	if s == start {
		card := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(k.border).Padding(0, 1).
			Render(k.bold(">_ termwise") + k.dim("  "+fxModel+" "+fxEffort) + "\n" +
				k.dim("directory: ") + fxCwd)
		top = append(top, strings.Split(card, "\n")...)
		top = append(top, "", "  To get started, ask a question or describe a task.",
			k.dim("  /model to switch · @ adds a file · ↑ for history"))
	} else {
		top = append(top, k.shaded(k.bold("› ")+fxUser, w), "")
		tools := fxTools
		if s == working {
			tools = fxTools[:1]
		}
		for _, t := range tools {
			top = append(top, k.dim("• ")+k.bold(t.verb)+" "+t.arg)
			if t.more > 0 {
				top = append(top, indent(t.out[:2], k.dim("  └ "), "    ")...)
				top = append(top, k.dim(fmt.Sprintf("    … +%d lines", t.more)))
			} else {
				top = append(top, k.dim("  └ ")+t.summary)
			}
		}
		if s == done {
			top = append(top, "")
			top = append(top, indent(k.markdown(fxAnswer, w-8), k.dim("• "), "  ")...)
			top = append(top, "", k.dim("─ Worked for 9s ")+k.rule(w-17))
		}
	}
	var bottom []string
	if s == working {
		bottom = append(bottom,
			k.acc(k.spin())+" "+k.bold(fxThinkTitle)+k.dim(fmt.Sprintf(" (%ds • esc to interrupt)", k.secs())),
			"",
			k.dim("• Queued"),
			k.dim("  ↳ "+fxQueued),
			"")
	}
	placeholder := "Ask a follow-up"
	if s == start {
		placeholder = "Ask termwise to do anything"
	}
	bottom = append(bottom,
		k.shaded("", w),
		k.shaded(k.bold(" › ")+k.dim(placeholder), w),
		k.shaded("", w),
		k.dim("  "+fxModel+" "+fxEffort+" · "+fxTokens+" tokens · "+fxCwd))
	return frame(top, bottom, w, h)
}

// ── C: Claude Code — ⏺/⎿ rows, collapsed thinking, a boxed prompt ────────

func drawClaude(k kit, s screen, w, h int) string {
	var top []string
	if s == start {
		box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(k.accent).Padding(0, 1).Width(min(w, 56)).
			Render(k.acc("✻ ") + k.bold("Welcome to termwise") + "\n\n" +
				k.dim("/help for commands, /model to switch") + "\n\n" +
				k.dim("cwd: "+fxCwd))
		top = append(top, strings.Split(box, "\n")...)
		top = append(top, "", k.dim(" Tips: @ adds a file to the prompt · ↑ recalls your history"))
	} else {
		top = append(top, k.shaded(k.dim("> ")+fxUser, w), "")
		if s == working {
			top = append(top, k.italic("✻ Thinking…"), "")
		} else {
			top = append(top, k.italic("✻ Thought for 4s (ctrl+o to show)"), "")
		}
		tools := fxTools
		if s == working {
			tools = fxTools[:1]
		}
		for _, t := range tools {
			top = append(top, k.okc("⏺ ")+k.bold(strings.ToUpper(t.verb[:1])+t.verb[1:])+"("+t.arg+")")
			top = append(top, k.dim("  ⎿  ")+k.dim(t.summary), "")
		}
		if s == done {
			top = append(top, indent(k.markdown(fxAnswer, w-8), "⏺ ", "  ")...)
		}
	}
	var bottom []string
	if s == working {
		bottom = append(bottom,
			k.acc(k.spin()+" "+fxThinkTitle+"…")+k.dim(fmt.Sprintf(" (%ds · ↓ 1.2k tokens · esc to interrupt)", k.secs())),
			k.dim("  ⎿  "+fxQueued+" (queued)"),
			"")
	}
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(k.border).Width(w).
		Render(k.dim("> "))
	bottom = append(bottom, strings.Split(box, "\n")...)
	left, right := "  ? for shortcuts", fxModel+" · "+fxEffort+"  "
	bottom = append(bottom, k.dim(left+strings.Repeat(" ", max(w-len(left)-len(right)-2, 1))+right))
	return frame(top, bottom, w, h)
}

// ── D: Rail — an accent bar for you, one-line tools, a status pill ──────

func drawRail(k kit, s screen, w, h int) string {
	var top []string
	if s == start {
		pad := func(s string, vis int) string { return strings.Repeat(" ", max((w-vis)/2, 0)) + s }
		meta := fxModel + " · " + fxEffort + " · " + fxCwd
		hints := "/ commands    @ add a file    ↑ history"
		top = append(top, "", "", "", "",
			pad(k.acc(k.bold("termwise")), 8),
			pad(k.dim(meta), len([]rune(meta))),
			"",
			pad(k.faint(hints), len([]rune(hints))))
	} else {
		top = append(top, k.acc("┃ ")+fxUser, "")
		if s == working {
			top = append(top, k.dim("  ◇ Thinking"))
			lines := wrap(k.thinkingSoFar(), w-6)
			top = append(top, indent(lines[max(len(lines)-2, 0):], k.faint("  │ "), k.faint("  │ "))...)
		} else {
			top = append(top, k.dim("  ◇ Thought for 4s"))
		}
		for i, t := range fxTools {
			if s == working && i == len(fxTools)-1 {
				top = append(top, "  "+k.acc(k.spin())+" "+k.bold(t.verb)+" "+t.arg)
				continue
			}
			top = append(top, "  "+k.okc("✓")+" "+k.bold(t.verb)+" "+t.arg+k.dim(" · "+t.summary))
		}
		if s == done {
			top = append(top, "")
			top = append(top, indent(k.markdown(fxAnswer, w-8), "  ", "  ")...)
			top = append(top, "", k.faint("  9s · "+fxTokens+" tokens"))
		}
	}
	var bottom []string
	if s == working {
		pill := lipgloss.NewStyle().Background(k.accent).Foreground(lipgloss.Color("0")).
			Render(fmt.Sprintf(" %s Thinking · %ds ", k.spin(), k.secs()))
		bottom = append(bottom, " "+pill+"  "+k.dim("esc to stop"),
			k.dim("  ▸ 1 queued: "+fxQueued))
	}
	bottom = append(bottom, k.rule(w), " "+k.acc("›")+" ", k.rule(w),
		k.dim(" "+fxModel+" · "+fxEffort+" · "+fxTokens+" tok"))
	return frame(top, bottom, w, h)
}
