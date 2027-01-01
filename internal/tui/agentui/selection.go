package agentui

import (
	"regexp"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// selectionState tracks an in-progress or completed mouse text selection.
// Coordinates are TUI-block-row indices (0 = header) and visible columns.
type selectionState struct {
	active              bool
	startLine, startCol int
	endLine, endCol     int
}

// has reports whether the selection covers at least one cell.
func (s selectionState) has() bool {
	if !s.active && s.startLine == 0 && s.endLine == 0 && s.startCol == 0 && s.endCol == 0 {
		return false
	}
	a, b := s.normalize()
	return a.line != b.line || a.col != b.col
}

type selPoint struct{ line, col int }

// normalize returns (start, end) in document order regardless of drag direction.
func (s selectionState) normalize() (selPoint, selPoint) {
	a := selPoint{s.startLine, s.startCol}
	b := selPoint{s.endLine, s.endCol}
	if b.line < a.line || (b.line == a.line && b.col < a.col) {
		return b, a
	}
	return a, b
}

// applySelectionToView applies inverse-video to every cell inside `sel` on
// the composed View output. Any row of the TUI block can be highlighted.
func applySelectionToView(view string, sel selectionState) string {
	if !sel.has() {
		return view
	}
	a, b := sel.normalize()
	lines := strings.Split(view, "\n")
	for i, line := range lines {
		if i < a.line || i > b.line {
			continue
		}
		colStart := 0
		colEnd := lipgloss.Width(line)
		if i == a.line {
			colStart = a.col
		}
		if i == b.line {
			colEnd = b.col
		}
		if colStart >= colEnd {
			continue
		}
		lines[i] = applyInverse(line, colStart, colEnd)
	}
	return strings.Join(lines, "\n")
}

// sgrEscape matches the escapes that set or reset text styling.
var sgrEscape = regexp.MustCompile(`\x1b\[[0-9;:]*m`)

// applyInverse wraps visible columns [colStart, colEnd) of `line` with
// inverse-video, re-arming it after every style change so resets like \x1b[0m
// don't silently drop the attribute mid-selection.
func applyInverse(line string, colStart, colEnd int) string {
	sel := ansi.Cut(line, colStart, colEnd)
	return ansi.Truncate(line, colStart, "") +
		"\x1b[7m" + sgrEscape.ReplaceAllString(sel, "$0\x1b[7m") + "\x1b[27m" +
		ansi.TruncateLeft(line, colEnd, "")
}

// extractSelection returns the plain (de-styled) text of the selection
// against the full content (joined by \n).
func extractSelection(content string, sel selectionState) string {
	if !sel.has() {
		return ""
	}
	a, b := sel.normalize()
	lines := strings.Split(content, "\n")
	var out []string
	for i := a.line; i <= b.line && i < len(lines); i++ {
		colStart := 0
		colEnd := lipgloss.Width(lines[i])
		if i == a.line {
			colStart = a.col
		}
		if i == b.line {
			colEnd = b.col
		}
		// A row's padding (the band behind your messages) is not text.
		out = append(out, strings.TrimRight(ansi.Strip(ansi.Cut(lines[i], colStart, colEnd)), " "))
	}
	return strings.Join(out, "\n")
}
