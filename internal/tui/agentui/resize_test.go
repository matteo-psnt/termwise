package agentui

import (
	"reflect"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Any change of size marks the burst for cleaning: narrowing leaves re-wrapped
// rows behind, and widening or growing taller can bring them back from the
// scrollback.
func TestEveryChangeOfSizeNeedsCleaning(t *testing.T) {
	for _, tc := range []struct {
		name string
		w, h int
		want bool
	}{
		{"narrower", 70, 40, true},
		{"wider", 120, 40, true},
		{"shorter", 100, 30, true},
		{"taller", 100, 50, true},
		{"same", 100, 40, false},
	} {
		m := newEventTestModel(t)
		m.ready, m.width, m.height = true, 100, 40
		m.noteResize(tc.w, tc.h)
		if m.resize.dirty != tc.want {
			t.Errorf("%s: dirty = %v, want %v", tc.name, m.resize.dirty, tc.want)
		}
	}
}

// Only the last settle timer of a burst cleans, and then it erases the screen
// before repainting the frame.
func TestTheLastSettleErasesThenRepaints(t *testing.T) {
	m := newEventTestModel(t)
	m.tuiTopRow = 3
	m.resize = resizeState{seq: 3, dirty: true}
	if _, cmd := m.handleResizeSettled(resizeSettledMsg{seq: 2}); cmd != nil {
		t.Error("a stale settle timer cleaned")
	}
	next, cmd := m.handleResizeSettled(resizeSettledMsg{seq: 3})
	if next.(Model).resize.dirty {
		t.Error("still dirty after cleaning")
	}
	steps := reflect.ValueOf(cmd())
	if steps.Kind() != reflect.Slice || steps.Len() != 3 {
		t.Fatalf("cmd = %T, want an erase, a clear and a repaint", cmd())
	}
	// The erase leaves the cursor on the frame's last row, counted from its
	// anchor, so the repaint lands where the frame was and not where the
	// terminal's re-wrapping pushed the cursor.
	want := eraseScreen + ansi.CursorPosition(1, 3+lipgloss.Height(m.render()))
	if raw, ok := steps.Index(0).Interface().(tea.Cmd)().(tea.RawMsg); !ok || raw.Msg != want {
		t.Errorf("first step = %#v, want %q", steps.Index(0).Interface().(tea.Cmd)(), want)
	}
	if got := steps.Index(1).Interface().(tea.Cmd)(); got != tea.ClearScreen() {
		t.Errorf("second step = %T, want a clear", got)
	}
	repaint := steps.Index(2).Interface().(tea.Cmd)()
	if _, ok := repaint.(repaintMsg); !ok {
		t.Fatalf("third step = %T, want a repaint", repaint)
	}
	// The repaint changes the view, invisibly, so the renderer draws it.
	before := next.(Model).View().Content
	after, _ := next.(Model).Update(repaint)
	if got := after.(Model).View().Content; got == before || ansi.Strip(got) != ansi.Strip(before) {
		t.Error("the repaint must change the view without changing what shows")
	}

	m.resize = resizeState{seq: 3}
	if _, cmd := m.handleResizeSettled(resizeSettledMsg{seq: 3}); cmd != nil {
		t.Error("cleaned with no change of size")
	}
}
