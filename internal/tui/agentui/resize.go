package agentui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// When the terminal gets narrower it re-wraps the rows already on screen,
// our frame included: a full-width separator becomes two rows, so the old
// frame stands taller than the renderer believes. The renderer erases and
// redraws only the rows it thinks it owns, and the re-wrapped surplus is
// left behind as a stale copy of the frame's top.
//
// Where it is left depends on the terminal and on the space below the
// frame: with the frame at the bottom of the screen the terminal scrolls and
// the surplus lands above the new frame; with room below, the old top stays
// put and the new frame is drawn lower. Either way the stale rows run from
// where the old frame's top ended up to the row above the new frame. We track
// the first by arithmetic as the sizes arrive, ask the terminal for the
// second once resizing settles, and blank the rows between.

// resizeSettle is how long the size must hold before the stale rows are
// cleared: a drag sends a burst of sizes, and clearing at each one would race
// the terminal's own re-wrapping.
const resizeSettle = 120 * time.Millisecond

// probeFlush is how long to wait after placing the cursor on the frame for
// the renderer to have drawn it there.
const probeFlush = 40 * time.Millisecond

type (
	resizeSettledMsg struct{ seq int }
	probeReadyMsg    struct{ seq int }
)

// resizeState follows one burst of resizes, from the first size that
// re-wraps the frame to the settle.
type resizeState struct {
	seq int // the latest resize; only its timers act
	// active is set once a narrowing has left stale rows to find.
	active bool
	// oldTop is the screen row the old frame's top has been pushed to, and
	// frameTop where the frame is believed to stand now.
	oldTop, frameTop int
	// surplus is the most rows the burst can have left behind, a cap on
	// what is cleared.
	surplus int
	// probing means the frame shows the real cursor at its top-left corner
	// so the terminal can say which row that is.
	probing bool
}

// rewrapSurplus returns how many extra rows view's lines take up once a
// terminal re-wraps them to width.
func rewrapSurplus(view string, width int) int {
	if width <= 0 {
		return 0
	}
	extra := 0
	for line := range strings.SplitSeq(view, "\n") {
		// Padding is drawn as erased cells, which a terminal does not wrap:
		// only the visible text counts.
		text := strings.TrimRight(ansi.Strip(line), " ")
		if w := ansi.StringWidth(text); w > width {
			extra += (w+width-1)/width - 1
		}
	}
	return extra
}

// noteResize works out where the frame now on screen ends up once the
// terminal re-wraps it to the new size, and starts (or restarts) the settle
// timer. Call it before the model takes the new size.
func (m *Model) noteResize(width, height int) tea.Cmd {
	rs := &m.resize
	rs.seq++
	seq := rs.seq
	settle := tea.Tick(resizeSettle, func(time.Time) tea.Msg { return resizeSettledMsg{seq: seq} })
	if !m.ready || m.width <= 0 {
		return settle
	}
	view := m.render()
	surplus := 0
	if width < m.width {
		surplus = rewrapSurplus(view, width)
	}
	if !rs.active {
		if surplus == 0 {
			return settle
		}
		rs.active = true
		rs.oldTop, rs.frameTop, rs.surplus = m.tuiTopRow, m.tuiTopRow, 0
	}
	// Stale rows from earlier in the burst plus the frame, re-wrapped. If
	// that no longer fits below oldTop the terminal scrolls everything up.
	frameH := strings.Count(view, "\n") + 1
	span := rs.frameTop - rs.oldTop + frameH + surplus
	if over := rs.oldTop + span - height; over > 0 {
		rs.oldTop -= over
	}
	rs.surplus += surplus
	// Until the terminal says otherwise, take the frame to sit at the
	// bottom of what it spans.
	rs.frameTop = rs.oldTop + span - frameH
	return settle
}

// handleResizeSettled shows the cursor at the frame's top-left corner so the
// next step can ask the terminal where the frame really is.
func (m Model) handleResizeSettled(msg resizeSettledMsg) (tea.Model, tea.Cmd) {
	if msg.seq != m.resize.seq || !m.resize.active {
		return m, nil
	}
	m.resize.probing = true
	seq := msg.seq
	return m, tea.Tick(probeFlush, func(time.Time) tea.Msg { return probeReadyMsg{seq: seq} })
}

func (m Model) handleProbeReady(msg probeReadyMsg) (tea.Model, tea.Cmd) {
	if msg.seq != m.resize.seq || !m.resize.probing {
		m.resize.probing = false
		return m, nil
	}
	return m, tea.RequestCursorPosition
}

// handleCursorPosition takes the frame's real top row from the terminal's
// answer and blanks the stale rows above it. The rows are addressed
// absolutely and the cursor is saved and restored around them, so the
// renderer's idea of where the cursor is stays true.
func (m Model) handleCursorPosition(msg tea.CursorPositionMsg) (tea.Model, tea.Cmd) {
	rs := m.resize
	m.resize = resizeState{seq: rs.seq}
	if !rs.probing {
		return m, nil
	}
	top := msg.Y
	m.tuiTopRow = top
	from := max(rs.oldTop, top-rs.surplus, 0)
	if from >= top {
		return m, nil
	}
	var b strings.Builder
	b.WriteString(ansi.SaveCursor)
	for row := from; row < top; row++ {
		fmt.Fprintf(&b, "%s%s", ansi.CursorPosition(1, row+1), ansi.EraseEntireLine)
	}
	b.WriteString(ansi.RestoreCursor)
	return m, tea.Raw(b.String())
}
