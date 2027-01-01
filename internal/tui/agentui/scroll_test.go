package agentui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/matteo-psnt/termwise/internal/agent"
)

// tall is a screen with more thread than fits, its rows numbered.
func tall(t *testing.T, state tuiState) Model {
	t.Helper()
	m := newScreen(t, state)
	var rows []string
	for i := range 60 {
		rows = append(rows, "row"+string(rune('A'+i/26))+string(rune('a'+i%26)))
	}
	m.thread = []ThreadEntry{UserEntry{Content: strings.Join(rows, "\n")}}
	m.refreshViewport()
	return m
}

// firstRow is the thread row at the top of the frame on screen.
func firstRow(m Model) string {
	return strings.TrimSpace(strings.Split(ansi.Strip(m.render()), "\n")[1])
}

var (
	wheelUp   = tea.MouseWheelMsg{Button: tea.MouseWheelUp}
	wheelDown = tea.MouseWheelMsg{Button: tea.MouseWheelDown}
)

func TestWheelHoldsItsPlaceWhileAReplyStreams(t *testing.T) {
	m := tall(t, stateIdle)
	m.state = stateThinking // the working line takes rows from the thread
	m = update(t, m, nil)
	bottom := m.vp.YOffset()
	m = update(t, m, wheelUp, wheelUp)
	if got, want := m.vp.YOffset(), bottom-2*m.vp.MouseWheelDelta; got != want {
		t.Errorf("two ticks moved to row %d, want %d", got, want)
	}
	before := firstRow(m)
	m = update(t, m, generationMsg{generation: 1, msg: eventsMsg{events: []agent.Event{agent.TextDelta{Text: "more\n\nand more"}}}})
	if got := firstRow(m); got != before {
		t.Errorf("the reply moved the top row from %q to %q", before, got)
	}
	for range 10 {
		m = update(t, m, wheelDown)
	}
	if m.userScrolled {
		t.Error("back at the bottom, the thread should follow the reply again")
	}
}

func TestSubmittingReturnsToTheBottom(t *testing.T) {
	for _, text := range []string{"next question", "/help", "/nonsense"} {
		m := tall(t, stateIdle)
		m = update(t, m, tea.KeyPressMsg{Code: tea.KeyPgUp})
		m.input.SetValue(text)
		m = update(t, m, enterKey)
		if m.userScrolled || !m.vp.AtBottom() {
			t.Errorf("%s: still scrolled up", text)
		}
	}
}

// A prompt queued during the turn is sent on its own later, maybe while you
// are reading further up.
func TestQueuedPromptDoesNotMoveTheReader(t *testing.T) {
	m := tall(t, stateThinking)
	m.turn.queued = []string{"next"}
	m = update(t, m, wheelUp, wheelUp, wheelUp)
	before := firstRow(m)
	m = update(t, m, generationMsg{generation: 1, msg: eventsMsg{events: []agent.Event{agent.Done{Text: "ok"}}}})
	if got := firstRow(m); got != before {
		t.Errorf("sending the queue moved the top row from %q to %q", before, got)
	}
}

// The rows a link is looked up by must be the rows on screen, which the
// working line moves during a turn.
func TestLinkRowsMatchTheScreenDuringATurn(t *testing.T) {
	m := tall(t, stateIdle)
	m.state = stateThinking
	m.thread = append(m.thread, AssistantEntry{Content: "https://example.com"})
	m.refreshViewport()
	m = update(t, m, nil)
	if len(m.links) != 1 {
		t.Fatalf("links = %+v", m.links)
	}
	row := 1 + m.links[0].Line - m.vp.YOffset()
	if got := strings.Split(ansi.Strip(m.render()), "\n")[row]; !strings.Contains(got, "https://example.com") {
		t.Errorf("row %d on screen is %q, want the link", row, got)
	}
}
