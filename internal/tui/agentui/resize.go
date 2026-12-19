package agentui

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// When the terminal changes size it re-wraps the rows already on screen, our
// frame included: narrower, a full-width separator becomes two rows and the
// old frame stands taller than the renderer believes; wider or taller, rows
// a narrowing pushed into the scrollback can come back down. The renderer
// erases and redraws only the rows it thinks it owns, so copies of the
// frame's top are left above it.
//
// Where those rows end up depends on the terminal, the space around the frame
// and how the drag went, and the terminal's own report of where the frame
// stands is unreliable after a change of height. So, as Gemini CLI does, once
// the size has held for a moment we erase the whole visible screen and have
// the renderer paint the frame again where it stands. Shell output still on
// screen above the frame goes too; the scrollback is left alone.

// resizeSettle is how long the size must hold before the screen is cleaned:
// a drag sends a burst of sizes, and cleaning at each one would race the
// terminal's own re-wrapping.
const resizeSettle = 200 * time.Millisecond

type (
	resizeSettledMsg struct{ seq int }
	// repaintMsg follows a clear: the view must change for the renderer to
	// paint it again.
	repaintMsg struct{}
)

// resizeState follows one burst of resizes to its settle.
type resizeState struct {
	seq   int  // the latest resize; only its timer acts
	dirty bool // the size changed during the burst
	// flip toggles a zero-width style reset at the end of the view: the
	// renderer skips a view equal to the last, even after a clear.
	flip bool
}

// eraseScreen erases every row on screen, leaving the cursor where it was so
// the renderer's idea of its position stays true. It is not ESC[2J, which
// some terminals carry out by moving the screen into the scrollback.
const eraseScreen = ansi.SaveCursor + ansi.CursorHomePosition + ansi.EraseScreenBelow + ansi.RestoreCursor

// noteResize records a new size and starts (or restarts) the settle timer.
// Call it before the model takes the new size.
func (m *Model) noteResize(width, height int) tea.Cmd {
	rs := &m.resize
	rs.seq++
	seq := rs.seq
	if m.ready && m.width > 0 && (width != m.width || height != m.height) {
		rs.dirty = true
	}
	return tea.Tick(resizeSettle, func(time.Time) tea.Msg { return resizeSettledMsg{seq: seq} })
}

// handleResizeSettled cleans the screen once the last size of a burst has
// held: erase it all, then repaint the frame in full.
func (m Model) handleResizeSettled(msg resizeSettledMsg) (tea.Model, tea.Cmd) {
	if msg.seq != m.resize.seq || !m.resize.dirty {
		return m, nil
	}
	m.resize.dirty = false
	return m, tea.Sequence(tea.Raw(eraseScreen), tea.ClearScreen,
		func() tea.Msg { return repaintMsg{} })
}

// viewSuffix is the invisible end of the view that makes a repaint differ
// from the frame before it.
func (m Model) viewSuffix() string {
	if m.resize.flip {
		return ansi.ResetStyle
	}
	return ""
}
