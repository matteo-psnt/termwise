package agentui

import "strings"

// popupHeight is the maximum number of terminal lines the TUI occupies.
// Inline mode (no alt screen) renders in place, so we cap the height to
// keep it feeling like a sized popup rather than a full-page takeover.
const popupHeight = 30

// inputRowHeight returns the row count of the input section between the
// viewport's bottom separator and the status line's top separator.
func (m Model) inputRowHeight() int {
	switch m.state {
	case stateApproval, stateCommandProposal, stateCommandProposalEdit:
		// The command block wraps to the viewport width and approval adds a
		// reason line, so both are variable height — measure rather than assume.
		if md := modeFor(m.state); md != nil {
			// The width alone: viewportDims measures this row to fit the height.
			return strings.Count(md.renderInputRow(m, max(m.width, 10)), "\n") + 1
		}
		return 4
	case stateAskPicker:
		if m.pending.picker != nil {
			return strings.Count(m.pending.picker.View(m.renderer), "\n") + 1
		}
	case stateSlashPicker:
		if m.slashPicker != nil {
			return strings.Count(m.slashPicker.View(m.renderer), "\n") + 1
		}
	case stateConfigEditor:
		if m.configEditor != nil {
			return strings.Count(configEditorMode{}.renderInputRow(m, 0), "\n") + 1
		}
	case stateIdle:
		// The idle prompt is a textarea that grows with multi-line input.
		return strings.Count(idleMode{}.renderInputRow(m, 0), "\n") + 1
	case stateThinking, stateJudging:
		// The live input; the working line sits above the box.
		return strings.Count(idleMode{}.renderInputRow(m, 0), "\n") + 1
	}
	return 1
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
	where := "  " + dim.Render(m.workDir)
	if m.gitBranch != "" {
		where += faint.Render(" · " + m.gitBranch)
	}
	return "\n" + where + "\n\n  " + faint.Render("/ commands   @ add a file   ↑ history")
}
