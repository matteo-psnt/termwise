package gallery

import (
	"fmt"
	"strings"
)

// ── E: Blend — today's frame and pickers' language, with the best of the
// others: a shaded band for your turns (B), reasoning that streams then
// folds to one line (C, D), one-line tools with an outcome (D), the working
// line above the input with the reasoning's headline (B), and a quiet
// footer on each finished turn (B).

func drawBlend(k kit, s screen, w, h int) string {
	meta := fxModel + " · " + fxEffort
	head := " " + k.acc(k.bold("termwise")) + " " + k.rule(w-len(meta)-14) + " " + k.dim(meta) + " " + k.rule(1)
	top := []string{head}
	if s == start {
		top = append(top, "",
			"   "+k.dim(fxCwd)+k.faint(" · "+fxBranch),
			"",
			"   "+k.faint("/ commands   @ add a file   ↑ history"))
	} else {
		top = append(top, "", k.shaded(" "+k.acc("›")+" "+fxUser, w), "")
		if s == working {
			top = append(top, " "+k.dim(mark(k.ind.think)+"Thinking"))
			lines := wrap(k.thinkingSoFar(), w-6)
			top = append(top, indent(lines[max(len(lines)-2, 0):], k.dim("   "), k.dim("   "))...)
			// Dim the streamed lines after indenting so the wrap holds.
			for i := len(top) - min(len(lines), 2); i < len(top); i++ {
				top[i] = k.dim(top[i])
			}
		} else {
			top = append(top, " "+k.dim(mark(k.ind.think)+"Thought for 4s"))
		}
		for i, t := range fxTools {
			if s == working && i == len(fxTools)-1 {
				top = append(top, " "+k.acc(mark(k.ind.toolRun))+k.dim(t.verb+" "+t.arg))
				continue
			}
			top = append(top, " "+k.okc(mark(k.ind.toolDone))+t.verb+" "+t.arg+k.dim("  "+t.summary))
		}
		if s == done {
			top = append(top, "")
			top = append(top, indent(k.markdown(fxAnswer, w-8), " "+k.acc(mark(k.ind.answer)), " "+strings.Repeat(" ", len([]rune(mark(k.ind.answer)))))...)
			top = append(top, "", "   "+k.faint(fmt.Sprintf("9s · %s tok", fxTokens)))
		}
	}
	var bottom []string
	if s == working {
		bottom = append(bottom,
			" "+k.acc(k.spin())+" "+fxThinkTitle+k.dim(fmt.Sprintf(" · %ds · esc to stop", k.secs())),
			"   "+k.dim(mark(k.ind.queued)+fxQueued)+k.faint("  queued"),
			"")
	}
	placeholder := ""
	if s == start {
		placeholder = k.faint("Ask anything")
	}
	bottom = append(bottom, k.rule(w), " "+k.acc("›")+" "+placeholder, k.rule(w),
		k.dim(" "+fxTokens+" tok")+strings.Repeat(" ", max(w-len(fxCwd)-len(fxTokens)-7, 1))+k.dim(fxCwd)+" ")
	return frame(top, bottom, w, h)
}
