package agentui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestRewrapSurplusCountsOnlyVisibleText(t *testing.T) {
	line := func(n int) string { return strings.Repeat("─", n) }
	for _, tc := range []struct {
		name  string
		view  string
		width int
		want  int
	}{
		{"fits", line(70), 70, 0},
		{"one over", line(71), 70, 1},
		{"two rows over", line(150), 70, 2},
		{"padding does not wrap", "hi" + strings.Repeat(" ", 98), 70, 0},
		{"styling does not count", "\x1b[90m" + line(70) + "\x1b[0m", 70, 0},
		{"padding after the style does not wrap", "\x1b[90mhi\x1b[0m" + strings.Repeat(" ", 98), 70, 0},
		{"padding in a foreground style does not wrap", "\x1b[38;5;252mhi" + strings.Repeat(" ", 98) + "\x1b[0m", 70, 0},
		{"painted padding wraps", "\x1b[48;5;236mhi" + strings.Repeat(" ", 98) + "\x1b[m", 70, 1},
		{"truecolour background wraps", "\x1b[48;2;1;2;3mhi" + strings.Repeat(" ", 98) + "\x1b[m", 70, 1},
		{"a reset ends the background", "\x1b[48;5;236mhi\x1b[0m" + strings.Repeat(" ", 98), 70, 0},
		{"a hyperlink is not text", "\x1b]8;;https://x.y\x07link\x1b]8;;\x07" + strings.Repeat(" ", 98), 70, 0},
		{"wide runes count double", strings.Repeat("界", 40), 70, 1},
		{"each line on its own", line(100) + "\n" + line(10) + "\n" + line(100), 70, 2},
	} {
		if got := rewrapSurplus(tc.view, tc.width); got != tc.want {
			t.Errorf("%s: rewrapSurplus = %d, want %d", tc.name, got, tc.want)
		}
	}
}

// rowsCleared returns the 1-based rows a clear sequence erases, in order.
func rowsCleared(t *testing.T, cmd tea.Cmd) []int {
	t.Helper()
	if cmd == nil {
		return nil
	}
	raw, ok := cmd().(tea.RawMsg)
	if !ok {
		t.Fatalf("cmd = %T, want a raw write", cmd())
	}
	s := raw.Msg.(string)
	if !strings.HasPrefix(s, ansi.SaveCursor) || !strings.HasSuffix(s, ansi.RestoreCursor) {
		t.Errorf("clear does not save and restore the cursor: %q", s)
	}
	var rows []int
	for _, part := range strings.Split(s, ansi.EraseEntireLine) {
		var row, col int
		if i := strings.LastIndex(part, "\x1b["); i >= 0 {
			if n, _ := fmt.Sscanf(part[i:], "\x1b[%d;%dH", &row, &col); n == 2 {
				rows = append(rows, row)
			}
		}
	}
	return rows
}

// The stale rows run from where the old top was pushed to down to the row
// above the frame the terminal reports, never past the burst's surplus.
func TestCursorReplyClearsRowsAboveTheFrame(t *testing.T) {
	for _, tc := range []struct {
		name            string
		oldTop, surplus int
		frameTop        int
		want            []int // 1-based rows
		wantNoClear     bool
	}{
		{name: "pushed up three", oldTop: 7, surplus: 3, frameTop: 10, want: []int{8, 9, 10}},
		{name: "drawn lower, old top kept", oldTop: 2, surplus: 5, frameTop: 4, want: []int{3, 4}},
		{name: "capped by the surplus", oldTop: 0, surplus: 2, frameTop: 9, want: []int{8, 9}},
		{name: "nothing above", oldTop: 4, surplus: 3, frameTop: 4, wantNoClear: true},
	} {
		m := newEventTestModel(t)
		m.resize = resizeState{seq: 1, active: true, probing: true, oldTop: tc.oldTop, surplus: tc.surplus}
		next, cmd := m.handleCursorPosition(tea.CursorPositionMsg{Y: tc.frameTop})
		got := next.(Model)
		if got.tuiTopRow != tc.frameTop {
			t.Errorf("%s: tuiTopRow = %d, want the reported %d", tc.name, got.tuiTopRow, tc.frameTop)
		}
		if got.resize.active || got.resize.probing {
			t.Errorf("%s: resize state not reset", tc.name)
		}
		if tc.wantNoClear {
			if cmd != nil {
				t.Errorf("%s: cleared rows %v, want none", tc.name, rowsCleared(t, cmd))
			}
			continue
		}
		if rows := rowsCleared(t, cmd); !equalInts(rows, tc.want) {
			t.Errorf("%s: cleared rows %v, want %v", tc.name, rows, tc.want)
		}
	}
}

// A cursor report nobody asked for (no probe pending) changes nothing.
func TestUnrequestedCursorReplyIsIgnored(t *testing.T) {
	m := newEventTestModel(t)
	m.tuiTopRow = 5
	next, cmd := m.handleCursorPosition(tea.CursorPositionMsg{Y: 12})
	if cmd != nil || next.(Model).tuiTopRow != 5 {
		t.Errorf("unprobed reply acted: cmd %v, top %d", cmd, next.(Model).tuiTopRow)
	}
}

// Only the last settle timer of a burst probes, and only after a narrowing
// left rows behind.
func TestOnlyTheLastSettleOfANarrowingProbes(t *testing.T) {
	m := newEventTestModel(t)
	m.resize = resizeState{seq: 3, active: true}
	if next, cmd := m.handleResizeSettled(resizeSettledMsg{seq: 2}); cmd != nil || next.(Model).resize.probing {
		t.Error("a stale settle timer probed")
	}
	if next, cmd := m.handleResizeSettled(resizeSettledMsg{seq: 3}); cmd == nil || !next.(Model).resize.probing {
		t.Error("the last settle timer did not probe")
	}
	m.resize = resizeState{seq: 3}
	if _, cmd := m.handleResizeSettled(resizeSettledMsg{seq: 3}); cmd != nil {
		t.Error("probed with nothing left behind")
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
