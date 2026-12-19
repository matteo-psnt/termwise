package agentui

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// When the terminal changes size it re-wraps the rows already on screen, our
// frame included: narrower, a full-width separator becomes two rows and the
// old frame stands taller than the renderer believes; wider or taller, rows
// a narrowing pushed into the scrollback can come back down. The renderer
// erases and redraws only the rows it thinks it owns, so copies of the
// frame's top are left above it.
//
// The renderer also draws relative to the cursor, and the re-wrapping moves
// the cursor: each narrowing would push the frame down by the rows its
// wrapped lines gained, and nothing brings it back. So once the size has held
// for a moment we erase the whole visible screen, put the cursor back where
// the renderer believes it is, counted from the frame's anchor row, and have
// the renderer paint the frame again. The frame stays where it was; shell
// output still on screen above it goes, and the scrollback is left alone.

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

// eraseScreen erases every row on screen. It is not ESC[2J, which some
// terminals carry out by moving the screen into the scrollback.
const eraseScreen = ansi.CursorHomePosition + ansi.EraseScreenBelow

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
// held: erase it all, then repaint the frame in full at its anchor row.
func (m Model) handleResizeSettled(msg resizeSettledMsg) (tea.Model, tea.Cmd) {
	if msg.seq != m.resize.seq || !m.resize.dirty {
		return m, nil
	}
	m.resize.dirty = false
	return m, tea.Sequence(tea.Raw(eraseScreen+m.rendererCursor()), tea.ClearScreen,
		func() tea.Msg { return repaintMsg{} })
}

// rendererCursor moves the cursor to where the renderer left it: column 0 of
// the frame's last row, the frame standing at its anchor row. The repaint
// moves from there to the frame's top.
func (m Model) rendererCursor() string {
	last := m.tuiTopRow + lipgloss.Height(m.render()) - 1
	return ansi.CursorPosition(1, last+1)
}

// viewSuffix is the invisible end of the view that makes a repaint differ
// from the frame before it.
func (m Model) viewSuffix() string {
	if m.resize.flip {
		return ansi.ResetStyle
	}
	return ""
}
