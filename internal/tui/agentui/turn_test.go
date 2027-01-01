package agentui

import (
	"context"
	"testing"
	"time"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/fantasy"

	"github.com/matteo-psnt/termwise/internal/agent"
	"github.com/matteo-psnt/termwise/internal/agent/agenttest"
	"github.com/matteo-psnt/termwise/internal/config"
	"github.com/matteo-psnt/termwise/internal/provider"
)

// withSession gives a test model a session on a scripted model that answers
// "ok", so a submitted prompt runs against it instead of a real provider.
func withSession(t *testing.T, m Model) Model {
	t.Helper()
	m.active.client = agenttest.New(agenttest.Step{Text: "ok"})
	m.session = agent.NewSession(agent.SessionConfig{})
	m.renderCache = &renderCache{}
	m.turn.streamIdx = -1
	if m.turn.ctx == nil {
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		m.turn.ctx, m.turn.cancel = ctx, cancel
	}
	if m.suggest.ctx == nil {
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		m.suggest.ctx, m.suggest.cancel = ctx, cancel
	}
	return m
}

// newEventTestModel is a model mid-turn, ready to have events applied.
func newEventTestModel(t *testing.T) Model {
	t.Helper()
	m := withSession(t, Model{
		shell: shell{
			turn:     turnState{activeGeneration: 1},
			active:   activeModel{contextWindow: 32_000},
			renderer: testRenderer(),
			vp:       viewport.New(viewport.WithWidth(80), viewport.WithHeight(10)),
			input:    textarea.New(),
		},
		state: stateThinking,
	})
	m.turn.events = make(chan agent.Event)
	return m
}

func applyAll(m Model, evs ...agent.Event) Model {
	gotModel, _ := m.handleEvents(eventsMsg{events: evs})
	return gotModel.(Model)
}

// Text typed while a turn runs is held, then sent as the next prompt when
// the turn ends.
func TestTypingWhileBusyQueuesUntilDone(t *testing.T) {
	m := newEventTestModel(t)
	m.input.SetValue("and then?")

	gotModel, _ := thinkingMode{}.handleKey(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	m = gotModel.(Model)
	if len(m.turn.queued) != 1 || m.input.Value() != "" {
		t.Fatalf("queued=%v input=%q", m.turn.queued, m.input.Value())
	}
	if m.state != stateThinking {
		t.Fatalf("queueing changed state to %v", m.state)
	}

	m = applyAll(m, agent.TextDelta{Text: "first answer"}, agent.Done{Text: "first answer"})

	if len(m.turn.queued) != 0 {
		t.Errorf("queue not sent: %v", m.turn.queued)
	}
	if m.state != stateThinking || m.turn.prompt != "and then?" {
		t.Errorf("state=%v prompt=%q; the queued text should have started a turn", m.state, m.turn.prompt)
	}
}

// Done and the channel close often arrive in one batch. When Done sends a
// queued prompt, the close belongs to the old run and must not end the new one.
func TestCloseAfterQueuedSendKeepsTheNewTurn(t *testing.T) {
	m := newEventTestModel(t)
	m.turn.queued = []string{"next"}

	gotModel, _ := m.handleEvents(eventsMsg{events: []agent.Event{agent.Done{Text: "a"}}, closed: true})
	m = gotModel.(Model)

	if m.state != stateThinking || m.turn.events == nil {
		t.Fatalf("state=%v events=%v; the queued turn was cut short", m.state, m.turn.events)
	}
}

// Esc puts queued text back in the input instead of sending it.
func TestInterruptRestoresQueuedText(t *testing.T) {
	m := newEventTestModel(t)
	m.turn.queued = []string{"never mind"}

	gotModel, _ := thinkingMode{}.handleKey(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	m = gotModel.(Model)

	if m.input.Value() != "never mind" || len(m.turn.queued) != 0 {
		t.Errorf("input=%q queued=%v", m.input.Value(), m.turn.queued)
	}
}

// A second approval key press must not block on the one-slot reply channel.
func TestApprovalRepliesOnlyOnce(t *testing.T) {
	m := newEventTestModel(t)
	reply := make(chan agent.Decision, 1)
	m = applyAll(m, agent.NeedsApproval{ID: "1", Command: "make", Reply: reply})
	if m.state != stateApproval {
		t.Fatalf("state = %v", m.state)
	}

	done := make(chan struct{})
	go func() {
		gotModel, _ := m.approvePendingBash()
		gotModel.(Model).denyPendingBash() // A second press must not block.
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("second reply blocked")
	}
	if d := <-reply; !d.Approved {
		t.Error("first reply lost")
	}
}

func TestAskAnswerGoesToTheRun(t *testing.T) {
	m := newEventTestModel(t)
	reply := make(chan string, 1)
	m = applyAll(m, agent.Ask{ID: "1", Question: "which?", Options: []string{"a", "b"}, Reply: reply})
	if m.state != stateAskPicker || m.pending.picker == nil {
		t.Fatalf("state = %v", m.state)
	}
	gotModel, _ := m.answerAsk("b")
	if got := <-reply; got != "b" {
		t.Errorf("answer = %q", got)
	}
	if gotModel.(Model).state != stateThinking {
		t.Error("answering should resume the turn")
	}
}

func TestRenderCacheReusesUnchangedEntries(t *testing.T) {
	r := testRenderer()
	c := &renderCache{}
	entries := []ThreadEntry{UserEntry{Content: "hi"}, AssistantEntry{Content: "one"}}
	first := r.RenderThread(entries, c)
	if r.RenderThread(entries, c) != first {
		t.Fatal("cached render differs")
	}
	entries[1] = AssistantEntry{Content: "two"}
	if second := r.RenderThread(entries, c); second == first {
		t.Error("changed entry was not re-rendered")
	}
	if got := r.RenderThread(entries[:1], c); got != r.RenderThread(entries[:1], nil) {
		t.Errorf("shrunk thread renders %q", got)
	}
}

// Quitting mid-turn must save the interrupted note, or a resumed session
// answers the abandoned prompt along with the next one.
func TestQuitMidTurnKeepsTheInterruptNote(t *testing.T) {
	m := newEventTestModel(t)
	m.active.client = agenttest.New(agenttest.Step{Block: true})
	m.startRun("long question")

	m.turn.cancel()
	m.waitForRun()

	h := m.session.History()
	if len(h) != 2 || h[1].Role != fantasy.MessageRoleUser {
		t.Fatalf("history = %+v, want prompt then interrupt note", h)
	}
}

func TestModelPickerUsesTheAccountsModels(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/config.toml"
	if err := config.SaveConfig(path, config.FileConfig{
		SelectedProvider: "chatgpt",
		Providers:        map[string]config.ProviderConfig{"chatgpt": {Auth: "chatgpt", Model: "gpt-6-luna"}},
	}); err != nil {
		t.Fatal(err)
	}
	m := newEventTestModel(t)
	m.cfgPath, m.active.provider = path, "chatgpt"
	next, _ := m.Update(liveModelsMsg{provider: "chatgpt", models: []provider.Model{{ID: "gpt-6-sol", DisplayName: "GPT-6-Sol"}}})
	opts := configuredModelOptions(next.(Model))
	if len(opts) != 1 || opts[0].Label != "GPT-6-Sol" || opts[0].Value != "chatgpt/gpt-6-sol" {
		t.Errorf("options = %+v", opts)
	}
}

func TestRetriedReplyIsNotShownTwice(t *testing.T) {
	m := applyAll(newEventTestModel(t),
		agent.TextDelta{Text: "The answer"}, agent.Retrying{}, agent.TextDelta{Text: "The answer is 4."})
	if e, _ := m.thread[len(m.thread)-1].(AssistantEntry); e.Content != "The answer is 4." {
		t.Errorf("reply = %q", e.Content)
	}
}
