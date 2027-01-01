package agentui

import (
	"context"
	"strings"
	"testing"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/agent"
)

func TestHandleThinkingKeyEscInterruptsRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	m := Model{
		shell: shell{
			turn: turnState{ctx: ctx, cancel: cancel, activeGeneration: 7},
			vp:   viewport.New(viewport.WithWidth(80), viewport.WithHeight(10)),
		},
		state: stateThinking,
	}

	gotModel, _ := thinkingMode{}.handleKey(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	got := gotModel.(Model)

	if got.state != stateIdle {
		t.Fatalf("expected stateIdle after interrupt, got %v", got.state)
	}
	if got.turn.activeGeneration != 0 {
		t.Fatalf("expected active generation to be cleared, got %d", got.turn.activeGeneration)
	}
	if len(got.thread) != 1 {
		t.Fatalf("expected one thread entry, got %d", len(got.thread))
	}
	if entry, ok := got.thread[0].(ErrorEntry); !ok || entry.Content != "Request interrupted." {
		t.Fatalf("expected interrupt entry, got %#v", got.thread[0])
	}

	select {
	case <-ctx.Done():
	default:
		t.Fatal("expected the original context to be canceled")
	}
}

func TestStaleEventsAreIgnored(t *testing.T) {
	m := newEventTestModel(t)
	m.turn.activeGeneration = 2

	gotModel, _ := m.handleGenerationMsg(generationMsg{
		generation: 1,
		msg:        eventsMsg{events: []agent.Event{agent.TextDelta{Text: "stale"}, agent.ToolStart{ID: "1", Name: "bash"}}},
	})
	got := gotModel.(Model)

	if len(got.thread) != 0 {
		t.Fatalf("expected stale events to be ignored, got %#v", got.thread)
	}
	if got.turn.activeGeneration != 2 {
		t.Fatalf("expected active generation to remain unchanged, got %d", got.turn.activeGeneration)
	}
}

// A run whose channel closes without Done or Failed must not leave the
// spinner running.
func TestSilentCloseReturnsToIdle(t *testing.T) {
	m := newEventTestModel(t)
	m.turn.activeGeneration = 3
	m.turn.events = make(chan agent.Event)
	m.state = stateThinking

	gotModel, _ := m.handleGenerationMsg(generationMsg{generation: 3, msg: eventsMsg{closed: true}})
	got := gotModel.(Model)

	if got.state != stateIdle || got.turn.activeGeneration != 0 {
		t.Fatalf("state=%v generation=%d", got.state, got.turn.activeGeneration)
	}
}

func TestTextDeltasStreamIntoOneEntry(t *testing.T) {
	m := applyAll(newEventTestModel(t),
		agent.ThinkingDelta{Text: "let me "}, agent.ThinkingDelta{Text: "check"}, agent.ThinkingDone{},
		agent.TextDelta{Text: "Hello"}, agent.TextDelta{Text: ", world"},
	)
	// Reasoning stays out of the thread: only the reply is there.
	if len(m.thread) != 1 {
		t.Fatalf("thread = %#v", m.thread)
	}
	if e, ok := m.thread[0].(AssistantEntry); !ok || e.Content != "Hello, world" {
		t.Errorf("reply = %#v", m.thread[0])
	}
}

func TestHandleInitialPromptSubmitsPrompt(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	suggestionCtx, suggestionCancel := context.WithCancel(context.Background())
	defer suggestionCancel()

	m := withSession(t, Model{
		shell: shell{
			turn:          turnState{ctx: ctx, cancel: cancel},
			suggest:       suggestionState{ctx: suggestionCtx, cancel: suggestionCancel},
			active:        activeModel{contextWindow: 32_000},
			vp:            viewport.New(viewport.WithWidth(80), viewport.WithHeight(10)),
			initialPrompt: "inspect the repo",
		},
		state: stateIdle,
	})

	gotModel, _ := m.handleInitialPrompt("inspect the repo")
	got := gotModel.(Model)

	if got.state != stateThinking {
		t.Fatalf("expected stateThinking after initial prompt, got %v", got.state)
	}
	if got.initialPrompt != "" {
		t.Fatalf("expected initialPrompt to be cleared, got %q", got.initialPrompt)
	}
	if len(got.thread) != 1 {
		t.Fatalf("expected one thread entry, got %d", len(got.thread))
	}
	if entry, ok := got.thread[0].(UserEntry); !ok || entry.Content != "inspect the repo" {
		t.Fatalf("expected user entry with prefill, got %#v", got.thread[0])
	}
	if got.turn.prompt != "inspect the repo" {
		t.Fatalf("expected the prompt to be sent, got %q", got.turn.prompt)
	}
}

func TestHandleIdleKeyTabAcceptsSuggestion(t *testing.T) {
	m := Model{
		shell: shell{
			suggest: suggestionState{text: "run the tests"},
			input:   textarea.New(),
			vp:      viewport.New(viewport.WithWidth(80), viewport.WithHeight(10)),
		},
		state: stateIdle,
	}

	gotModel, _ := idleMode{}.handleKey(m, tea.KeyPressMsg{Code: tea.KeyTab})
	got := gotModel.(Model)

	if got.input.Value() != "run the tests" {
		t.Fatalf("expected suggestion to be inserted, got %q", got.input.Value())
	}
	if got.suggest.text != "" {
		t.Fatalf("expected suggestion to be cleared after accept, got %q", got.suggest.text)
	}
}

func TestBuildSuggestionPromptIncludesOriginalRequestAndCommand(t *testing.T) {
	prompt := buildSuggestionPrompt([]ThreadEntry{
		UserEntry{Content: "fix the flaky test"},
		AssistantEntry{Content: "I found the race and updated the test."},
		CommandEntry{Content: "go test ./..."},
	})

	if !strings.Contains(prompt, "Original user request:\nfix the flaky test") {
		t.Fatalf("expected original request in prompt, got %q", prompt)
	}
	if !strings.Contains(prompt, "Assistant: $ go test ./...") {
		t.Fatalf("expected command entry in prompt, got %q", prompt)
	}
}

// Text is cut between characters, never inside one.
func TestSuggestionTextIsCutBetweenCharacters(t *testing.T) {
	if got := sanitizeSuggestionText(strings.Repeat("é", 20), 10); got != strings.Repeat("é", 7)+"..." {
		t.Errorf("got %q", got)
	}
	if want := strings.Repeat("é", 10); sanitizeSuggestionText(want, 10) != want {
		t.Error("text within the limit was cut")
	}
}

func TestShouldFilterSuggestion(t *testing.T) {
	tests := []struct {
		suggestion string
		filtered   bool
	}{
		{suggestion: "run the tests", filtered: false},
		{suggestion: "Looks good", filtered: true},
		{suggestion: "What about logs?", filtered: true},
		{suggestion: "yes", filtered: false},
	}

	for _, tt := range tests {
		if got := shouldFilterSuggestion(tt.suggestion); got != tt.filtered {
			t.Fatalf("shouldFilterSuggestion(%q) = %v, want %v", tt.suggestion, got, tt.filtered)
		}
	}
}

func TestProposalStoresShellCommand(t *testing.T) {
	m := applyAll(newEventTestModel(t), agent.Done{Proposal: "go test ./..."})

	if m.shellCommand != "go test ./..." || m.state != stateCommandProposal {
		t.Fatalf("shell command %q, state %v", m.shellCommand, m.state)
	}
}

func TestSubmitMessageClearsPendingShellCommand(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	suggestionCtx, suggestionCancel := context.WithCancel(context.Background())
	defer suggestionCancel()

	m := withSession(t, Model{
		shell: shell{
			turn:         turnState{ctx: ctx, cancel: cancel},
			suggest:      suggestionState{ctx: suggestionCtx, cancel: suggestionCancel},
			active:       activeModel{contextWindow: 32_000},
			vp:           viewport.New(viewport.WithWidth(80), viewport.WithHeight(10)),
			shellCommand: "go test ./...",
		},
		state: stateIdle,
	})

	gotModel, _ := m.submitMessage("next question")
	got := gotModel.(Model)

	if got.exitShellCommand() != "" {
		t.Fatalf("expected shell result to clear on new prompt, got %q", got.shellCommand)
	}
}

func TestTextReplyClearsShellCommand(t *testing.T) {
	m := newEventTestModel(t)
	m.shellCommand = "go test ./..."
	m = applyAll(m, agent.TextDelta{Text: "plain text"}, agent.Done{Text: "plain text"})

	if m.exitShellCommand() != "" {
		t.Fatalf("expected shell result to clear after plain text response, got %q", m.shellCommand)
	}
}

// Only the accept key puts a proposed command on the prompt. Ctrl+C and the
// close key leave the shell line as the user had it.
func TestQuitKeysDoNotHandOverAnUnacceptedProposal(t *testing.T) {
	for _, key := range []tea.KeyPressMsg{
		{Code: 'c', Mod: tea.ModCtrl},
		{Code: 't', Mod: tea.ModCtrl}, // the close key below
	} {
		m := applyAll(newEventTestModel(t), agent.Done{Proposal: "rm -rf build"})
		m.closeKey = "^T"
		next, _ := m.handleKey(key)
		if got := next.(Model).exitShellCommand(); got != "" {
			t.Errorf("%s at a proposal handed %q to the shell", key.String(), got)
		}
	}
	m := applyAll(newEventTestModel(t), agent.Done{Proposal: "rm -rf build"})
	next, _ := m.handleKey(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if got := next.(Model).exitShellCommand(); got != "rm -rf build" {
		t.Errorf("accept handed %q, want the command", got)
	}
}
