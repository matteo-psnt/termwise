package agentui

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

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
		if w := paintedWidth(line); w > width {
			extra += (w+width-1)/width - 1
		}
	}
	return extra
}

// paintedWidth is how many columns of line a terminal re-wraps: up to its
// last visible character or its last cell painted with a background.
// Trailing spaces with no background are drawn as erased cells, which a
// terminal does not wrap; the band behind your messages is painted, and
// wraps like text.
func paintedWidth(line string) int {
	col, last := 0, 0
	bg := false
	for i := 0; i < len(line); {
		if line[i] == ansi.ESC {
			n := skipEscape(line[i:], &bg)
			i += n
			continue
		}
		r, size := utf8.DecodeRuneInString(line[i:])
		i += size
		col += ansi.StringWidth(string(r))
		if r != ' ' || bg {
			last = col
		}
	}
	return last
}

// skipEscape returns the length of the escape sequence at the start of s,
// following whether an SGR sequence sets or clears the background.
func skipEscape(s string, bg *bool) int {
	if len(s) < 2 {
		return len(s)
	}
	switch s[1] {
	case '[': // CSI: parameters, then a final byte in @–~
		for j := 2; j < len(s); j++ {
			if c := s[j]; c >= 0x40 && c <= 0x7e {
				if c == 'm' {
					trackBackground(s[2:j], bg)
				}
				return j + 1
			}
		}
		return len(s)
	case ']': // OSC (a hyperlink), ended by BEL or ESC \
		for j := 2; j < len(s); j++ {
			if s[j] == 0x07 {
				return j + 1
			}
			if s[j] == ansi.ESC && j+1 < len(s) && s[j+1] == '\\' {
				return j + 2
			}
		}
		return len(s)
	}
	return 2
}

// trackBackground applies one SGR parameter list to whether a background
// colour is set.
func trackBackground(params string, bg *bool) {
	ps := strings.FieldsFunc(params, func(r rune) bool { return r == ';' || r == ':' })
	if len(ps) == 0 {
		*bg = false
		return
	}
	for i := 0; i < len(ps); i++ {
		switch n, _ := strconv.Atoi(ps[i]); {
		case n == 0 || n == 49:
			*bg = false
		case n == 48:
			*bg = true
			// 48;5;n or 48;2;r;g;b: skip the colour's own numbers.
			if i+1 < len(ps) && ps[i+1] == "5" {
				i += 2
			} else if i+1 < len(ps) && ps[i+1] == "2" {
				i += 4
			}
		case n == 38 || n == 58:
			// A foreground or underline colour: skip its numbers too.
			if i+1 < len(ps) && ps[i+1] == "5" {
				i += 2
			} else if i+1 < len(ps) && ps[i+1] == "2" {
				i += 4
			}
		case (n >= 40 && n <= 47) || (n >= 100 && n <= 107):
			*bg = true
		}
	}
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
