package agentui

import "charm.land/lipgloss/v2"

// popupHeight is the maximum number of terminal lines the TUI occupies.
// Inline mode (no alt screen) renders in place, so we cap the height to
// keep it feeling like a sized popup rather than a full-page takeover.
const popupHeight = 30

// inputRowHeight returns the row count of what renderedView draws between the
// two separators.
func (m Model) inputRowHeight() int {
	if m.showHelp {
		return lipgloss.Height(m.renderHelpOverlay())
	}
	// The width alone: viewportDims measures this row to fit the height.
	return lipgloss.Height(m.renderInputRow(max(m.width, 10)))
}

// totalViewHeight returns the total row count of the View() output for the
// current state: header(1) + viewport + sep(1) + input + sep(1) + bottom.
// The bottom region is the status line normally, or the slash dropdown when
// it's visible.
func (m Model) totalViewHeight() int {
	_, vpH := m.viewportDims()
	return vpH + m.chromeHeight()
}

// chromeHeight is every row but the thread's: header, the blank row under
// the thread, the working line and its queue, two separators, the input area, and the status line or the
// dropdown in its place.
func (m Model) chromeHeight() int {
	bottomH := 1 // status line
	if m.state == stateIdle {
		if matches, _ := m.visibleDropdown(); len(matches) > 0 {
			bottomH = min(len(matches), slashDropdownMaxRows)
		}
	}
	return 4 + m.workingHeight() + m.inputRowHeight() + bottomH
}

// viewportDims calculates viewport dimensions from terminal size.
func (m Model) viewportDims() (width, height int) {
	// Layout: header(1) | viewport | blank(1) | sep(1) | input(1) | sep(1) | status(1)
	innerW := max(m.width, 10)
	// One row short of the terminal at most, as Gemini CLI keeps its live
	// region: a frame filling the screen loses track of where it stands
	// when the window then grows taller.
	h := popupHeight
	if m.height > 0 && m.height-1 < h {
		h = max(m.height-1, 1)
	}
	innerH := max(h-6, 3) // header(1) + blank(1) + sep(1) + input(1) + sep(1) + status(1)
	// While a turn runs the working line and its queue sit above the input,
	// so the thread gives up their rows rather than the header scrolling off
	// the top.
	innerH = max(innerH-m.workingHeight(), 3)
	// A panel in the input area (a picker, a proposal) takes rows from the
	// thread, so the frame never outgrows the screen: an inline frame taller
	// than the terminal is redrawn in full on every tick.
	if m.height > 0 {
		innerH = min(innerH, max(h-m.chromeHeight(), 0))
	}
	return innerW, innerH
}

// fitViewport sizes the thread to the rows the rest of the frame leaves it.
// That changes with the state, and scrolling and link clicks count rows from
// the thread's position, so it runs after every update.
func (m Model) fitViewport() Model {
	_, h := m.viewportDims()
	if m.vp.Height() == h {
		return m
	}
	m.vp.SetHeight(h)
	if !m.userScrolled || m.vp.AtBottom() {
		m.userScrolled = false
		m.vp.GotoBottom()
	}
	return m
}

// refreshViewport re-renders the thread, updates viewport content, and
// re-indexes URL positions for click-to-open handling.
func (m *Model) refreshViewport() {
	content := m.renderer.RenderThread(m.thread, m.renderCache)
	if content == "" {
		content = m.emptyStateHint()
	}
	m.vp.SetContent(content)
	m.links = findLinks(content)
	if !m.userScrolled {
		m.vp.GotoBottom()
	}
}

// emptyStateHint is the start screen: where termwise is working and the
// keys worth knowing.
//
//	~/Projects/termwise · main
//
//	/ commands   @ add a file   ↑ history
func (m Model) emptyStateHint() string {
	dim := m.renderer.styles.ActionHints
	faint := m.renderer.styles.ToolCall
	if m.mode == modeExplain {
		return dim.Render("  What command should I explain? Paste it below.")
	}
	where := "  " + dim.Render(m.dir.short)
	if m.dir.branch != "" {
		where += faint.Render(" · " + m.dir.branch)
	}
	return "\n" + where + "\n\n  " + faint.Render("/ commands   @ add a file   ↑ history")
}

// clampAnchor enforces tuiTopRow + totalViewHeight() <= m.height. When state
// inflates the rendered height past what fits below the current anchor, the
// terminal scrolls and tuiTopRow moves up to track that.
func (m Model) clampAnchor() Model {
	if m.height <= 0 {
		return m
	}
	totalH := m.totalViewHeight()
	maxTop := max(m.height-totalH, 0)
	if m.tuiTopRow > maxTop {
		m.tuiTopRow = maxTop
	}
	m.tuiTopRow = max(m.tuiTopRow, 0)
	return m
}
