package agentui

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// A proposed or approved command is shown wrapped, never cut: long
// pipelines are the normal case.
func TestCommandLinesWrapAndKeepTheWholeCommand(t *testing.T) {
	m := Model{}
	m.renderer = testRenderer()
	cmd := "find . -type f -exec du -h {} + | sort -hr | head -20 | awk '{print $2}' | xargs wc -l"
	lines := m.commandLines(cmd, 40)
	if len(lines) < 3 {
		t.Errorf("got %d lines; expected the command to wrap", len(lines))
	}
	var plain []string
	for _, l := range lines {
		if w := lipgloss.Width(l); w > 40 {
			t.Errorf("line %q is %d wide, want <= 40", ansi.Strip(l), w)
		}
		plain = append(plain, strings.TrimPrefix(strings.TrimSpace(ansi.Strip(l)), "$ "))
	}
	joined := strings.Join(plain, " ")
	for _, token := range strings.Fields(cmd) {
		if !strings.Contains(joined, token) {
			t.Errorf("token %q lost in wrapping\ngot: %s", token, joined)
		}
	}
}

func TestWrapToWidthHardBreaksUnbrokenTokens(t *testing.T) {
	segs := wrapToWidth(strings.Repeat("x", 50), 10)
	if len(segs) < 5 {
		t.Fatalf("got %d segments for a 50-char token at width 10", len(segs))
	}
	for i, s := range segs {
		if lipgloss.Width(s) > 10 {
			t.Errorf("segment %d is %d wide, want <= 10: %q", i, lipgloss.Width(s), s)
		}
	}
}

func TestWrapToWidthLeavesShortLinesAlone(t *testing.T) {
	if got := wrapToWidth("ls -la", 40); len(got) != 1 || got[0] != "ls -la" {
		t.Errorf("wrapToWidth() = %q", got)
	}
}

// A picker in the input area takes rows from the thread rather than growing
// the frame past the terminal: an inline frame taller than the screen is
// redrawn in full on every tick.
func TestPickerFrameFitsTheTerminal(t *testing.T) {
	for _, height := range []int{24, 30, 50} {
		m := newEventTestModel(t)
		m.state = stateIdle
		m.ready = true
		m.width, m.height = 80, height
		got, _ := runTheme(m, nil)
		m = got.(Model)
		if m.state != stateSlashPicker {
			t.Fatalf("state = %v, want the theme picker open", m.state)
		}
		if lines := lipgloss.Height(m.fitViewport().render()); lines > min(height, popupHeight) {
			t.Errorf("height %d: frame is %d lines", height, lines)
		}
	}
}

// The working line and each queued message sit above the input box; the
// thread gives up their rows so the frame keeps its size.
func TestWorkingLineSitsAboveTheInputAndTheFrameFits(t *testing.T) {
	for _, height := range []int{20, 30, 50} {
		m := newEventTestModel(t)
		m.ready = true
		m.width, m.height = 80, height
		m.state = stateThinking
		m.turn.activity = "reading scripts/deploy.sh"
		m.turn.queued = []string{"then check staging", "and the\nlogs"}
		lines := strings.Split(m.fitViewport().render(), "\n")
		if got, want := len(lines), m.totalViewHeight(); got != want {
			t.Errorf("height %d: frame is %d lines, totalViewHeight says %d", height, got, want)
		}
		if len(lines) > min(height, popupHeight) {
			t.Errorf("height %d: frame is %d lines", height, len(lines))
		}
		status, firstSep := -1, -1
		for i, l := range lines {
			plain := ansi.Strip(l)
			if strings.Contains(plain, "Reading scripts/deploy.sh") {
				status = i
			}
			if firstSep < 0 && i > 0 && strings.HasPrefix(plain, "───") {
				firstSep = i
			}
		}
		if status < 0 || firstSep < 0 || status > firstSep {
			t.Fatalf("height %d: working line at row %d, input box from row %d\n%s", height, status, firstSep, ansi.Strip(m.render()))
		}
		for i, want := range []string{"↳ then check staging", "↳ and the…"} {
			if got := ansi.Strip(lines[status+1+i]); !strings.Contains(got, want) {
				t.Errorf("height %d: queued row %d = %q, want %q", height, i, got, want)
			}
		}
	}
}

// A long queue shows its first rows and a count, so it can't push the frame
// past a short terminal.
func TestLongQueueIsCapped(t *testing.T) {
	m := newEventTestModel(t)
	m.ready = true
	m.width, m.height = 80, 14
	m.state = stateThinking
	m.turn.queued = []string{"a", "b", "c", "d", "e", "f"}
	// The real input: one row, no line numbers.
	m.input.ShowLineNumbers = false
	m.input.SetHeight(1)
	out := ansi.Strip(m.fitViewport().render())
	if lines := strings.Count(out, "\n") + 1; lines > 14 || lines != m.totalViewHeight() {
		t.Errorf("frame is %d lines (totalViewHeight %d) on a 14-row terminal", lines, m.totalViewHeight())
	}
	if !strings.Contains(out, "↳ b") || strings.Contains(out, "↳ c") || !strings.Contains(out, "↳ +4 more") {
		t.Errorf("queue rows wrong:\n%s", out)
	}
}

// A blank row always parts the thread from the input box, at the bottom of
// the thread and scrolled up into it.
func TestBlankRowAboveTheInput(t *testing.T) {
	m := newEventTestModel(t)
	m.ready = true
	m.width, m.height = 80, 30
	m.state = stateIdle
	for i := range 40 {
		m.thread = append(m.thread, AssistantEntry{Content: fmt.Sprintf("line %d", i)})
	}
	vpW, vpH := m.viewportDims()
	m.vp.SetWidth(vpW)
	m.vp.SetHeight(vpH)
	m.refreshViewport()
	rowAboveInput := func() string {
		lines := strings.Split(ansi.Strip(m.render()), "\n")
		for i, l := range lines {
			if strings.HasPrefix(l, "───") {
				return lines[i-1]
			}
		}
		t.Fatal("no separator above the input")
		return ""
	}
	if got := rowAboveInput(); strings.TrimSpace(got) != "" {
		t.Errorf("at the bottom, the row above the input is %q, want blank", got)
	}
	m.vp.ScrollUp(5)
	m.userScrolled = true
	if got := rowAboveInput(); strings.TrimSpace(got) != "" {
		t.Errorf("scrolled up, the row above the input is %q, want blank", got)
	}
}
