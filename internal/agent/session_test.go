package agent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"charm.land/fantasy"
	fanthropic "charm.land/fantasy/providers/anthropic"

	"github.com/matteo-psnt/termwise/internal/agent/agenttest"
	"github.com/matteo-psnt/termwise/internal/agent/tools"
	"github.com/matteo-psnt/termwise/internal/provider"
)

func newTestSession(m fantasy.LanguageModel, defs []provider.ToolDef) *Session {
	return NewSession(SessionConfig{
		Model:        m,
		ProviderName: "fake",
		ModelID:      "fake-model",
		System:       "system",
		Tools:        defs,
	})
}

// collect drains a run, answering approvals and asks with the given handlers.
func collect(t *testing.T, ch <-chan Event, approve func(NeedsApproval) Decision, ask func(Ask) string) []Event {
	t.Helper()
	var out []Event
	timeout := time.After(5 * time.Second)
	for {
		select {
		case e, ok := <-ch:
			if !ok {
				return out
			}
			out = append(out, e)
			switch e := e.(type) {
			case NeedsApproval:
				e.Reply <- approve(e)
			case Ask:
				e.Reply <- ask(e)
			}
		case <-timeout:
			t.Fatal("run did not finish")
		}
	}
}

func lastEvent(t *testing.T, evs []Event) Event {
	t.Helper()
	if len(evs) == 0 {
		t.Fatal("no events")
	}
	return evs[len(evs)-1]
}

func toolResultTexts(t *testing.T, msgs []fantasy.Message) []string {
	t.Helper()
	var out []string
	for _, m := range msgs {
		for _, p := range m.Content {
			tr, ok := fantasy.AsMessagePart[fantasy.ToolResultPart](p)
			if !ok {
				continue
			}
			switch o := tr.Output.(type) {
			case fantasy.ToolResultOutputContentText:
				out = append(out, o.Text)
			case fantasy.ToolResultOutputContentError:
				out = append(out, "error: "+o.Error.Error())
			}
		}
	}
	return out
}

func TestRunTextReply(t *testing.T) {
	m := agenttest.New(agenttest.Step{Text: "hello", Usage: fantasy.Usage{InputTokens: 10, OutputTokens: 2, CacheReadTokens: 5}})
	s := newTestSession(m, tools.HeadlessDefs)

	evs := collect(t, s.Run(context.Background(), "hi"), nil, nil)

	done, ok := lastEvent(t, evs).(Done)
	if !ok || done.Text != "hello" || done.Proposal != "" {
		t.Fatalf("last event = %#v", lastEvent(t, evs))
	}
	var sawDelta, sawUsage bool
	for _, e := range evs {
		switch e := e.(type) {
		case TextDelta:
			sawDelta = e.Text == "hello"
		case Usage:
			sawUsage = e.ContextTokens == 15
		}
	}
	if !sawDelta || !sawUsage {
		t.Errorf("delta=%v usage=%v in %#v", sawDelta, sawUsage, evs)
	}
	if h := s.History(); len(h) != 2 || h[0].Role != fantasy.MessageRoleUser || h[1].Role != fantasy.MessageRoleAssistant {
		t.Errorf("history = %#v", h)
	}
}

func TestRunReadToolThenReply(t *testing.T) {
	m := agenttest.New(
		agenttest.Step{ToolCalls: []agenttest.ToolCall{{ID: "c1", Name: "glob", Input: `{"pattern":"*.go"}`}}},
		agenttest.Step{Text: "found them"},
	)
	s := newTestSession(m, tools.HeadlessDefs)

	evs := collect(t, s.Run(context.Background(), "list go files"), nil, nil)

	var start ToolStart
	var end ToolEnd
	for _, e := range evs {
		switch e := e.(type) {
		case ToolStart:
			start = e
		case ToolEnd:
			end = e
		}
	}
	if start.ID != "c1" || start.Name != "glob" || end.ID != "c1" {
		t.Errorf("start=%#v end=%#v", start, end)
	}
	if done, ok := lastEvent(t, evs).(Done); !ok || done.Text != "found them" || done.Turns != 2 {
		t.Fatalf("last = %#v", lastEvent(t, evs))
	}
	if len(m.Calls()) != 2 {
		t.Fatalf("model calls = %d", len(m.Calls()))
	}
	if got := toolResultTexts(t, s.History()); len(got) != 1 {
		t.Errorf("tool results in history = %v", got)
	}
}

func TestRunCommandEndsTheTurn(t *testing.T) {
	m := agenttest.New(agenttest.Step{ToolCalls: []agenttest.ToolCall{{ID: "c1", Name: "command", Input: `{"content":"  lsof -i :8080 "}`}}})
	s := newTestSession(m, tools.HeadlessDefs)

	evs := collect(t, s.Run(context.Background(), "port"), nil, nil)

	done, ok := lastEvent(t, evs).(Done)
	if !ok || done.Proposal != "lsof -i :8080" {
		t.Fatalf("last = %#v", lastEvent(t, evs))
	}
	if len(m.Calls()) != 1 {
		t.Errorf("model called %d times; the command tool must stop the turn", len(m.Calls()))
	}
}

func TestRunDeniedBashSendsReasonToModel(t *testing.T) {
	m := agenttest.New(
		agenttest.Step{ToolCalls: []agenttest.ToolCall{{ID: "c1", Name: "bash", Input: `{"command":"rm -rf /tmp/x"}`}}},
		agenttest.Step{Text: "ok, not running it"},
	)
	s := newTestSession(m, tools.HeadlessDefs)
	s.cfg.NeedsApproval = func(string) bool { return true }

	var asked string
	evs := collect(t, s.Run(context.Background(), "clean"), func(na NeedsApproval) Decision {
		asked = na.Command
		return Decision{Reason: "error: judge said no"}
	}, nil)

	if asked != "rm -rf /tmp/x" {
		t.Errorf("approval asked for %q", asked)
	}
	if _, ok := lastEvent(t, evs).(Done); !ok {
		t.Fatalf("last = %#v", lastEvent(t, evs))
	}
	got := toolResultTexts(t, s.History())
	if len(got) != 1 || !strings.Contains(got[0], "judge said no") {
		t.Errorf("tool results = %v", got)
	}
}

func TestRunApprovedBashRuns(t *testing.T) {
	m := agenttest.New(
		agenttest.Step{ToolCalls: []agenttest.ToolCall{{ID: "c1", Name: "bash", Input: `{"command":"echo approved-ran"}`}}},
		agenttest.Step{Text: "done"},
	)
	s := newTestSession(m, tools.HeadlessDefs)
	s.cfg.NeedsApproval = func(string) bool { return true }

	collect(t, s.Run(context.Background(), "go"), func(NeedsApproval) Decision { return Decision{Approved: true} }, nil)

	got := toolResultTexts(t, s.History())
	if len(got) != 1 || !strings.Contains(got[0], "approved-ran") {
		t.Errorf("tool results = %v", got)
	}
}

func TestRunAskRelaysAnswer(t *testing.T) {
	m := agenttest.New(
		agenttest.Step{ToolCalls: []agenttest.ToolCall{{ID: "c1", Name: "ask", Input: `{"question":"which?","options":["a","b"]}`}}},
		agenttest.Step{Text: "using b"},
	)
	s := newTestSession(m, tools.Defs)

	var q Ask
	collect(t, s.Run(context.Background(), "pick"), nil, func(a Ask) string {
		q = a
		return "b"
	})

	if q.Question != "which?" || len(q.Options) != 2 {
		t.Errorf("ask = %#v", q)
	}
	if got := toolResultTexts(t, s.History()); len(got) != 1 || got[0] != "b" {
		t.Errorf("tool results = %v", got)
	}
}

func TestRunCancelClosesWithoutFailure(t *testing.T) {
	m := agenttest.New(agenttest.Step{Block: true})
	s := newTestSession(m, tools.HeadlessDefs)

	ctx, cancel := context.WithCancel(context.Background())
	ch := s.Run(ctx, "slow")
	cancel()
	for _, e := range collect(t, ch, nil, nil) {
		if _, ok := e.(Failed); ok {
			t.Errorf("cancelled run reported failure: %#v", e)
		}
	}
	h := s.History()
	if len(h) != 2 || h[0].Role != fantasy.MessageRoleUser || h[1].Role != fantasy.MessageRoleUser {
		t.Fatalf("history after cancel = %#v", h)
	}
	if tp, _ := fantasy.AsMessagePart[fantasy.TextPart](h[1].Content[0]); tp.Text != interruptedNote {
		t.Errorf("want the interrupt noted, got %#v", h[1])
	}
}

func TestRunProviderErrorFails(t *testing.T) {
	m := agenttest.New(agenttest.Step{Err: &fantasy.ProviderError{StatusCode: 401, Message: "bad key"}})
	s := newTestSession(m, tools.HeadlessDefs)

	evs := collect(t, s.Run(context.Background(), "hi"), nil, nil)

	f, ok := lastEvent(t, evs).(Failed)
	if !ok {
		t.Fatalf("last = %#v", lastEvent(t, evs))
	}
	var pe *provider.Error
	if !errors.As(f.Err, &pe) || pe.Kind != provider.ErrAuth {
		t.Errorf("err = %v", f.Err)
	}
}

func TestHistoryRoundTripKeepsThinkingSignature(t *testing.T) {
	h := []fantasy.Message{
		fantasy.NewUserMessage("hi"),
		{
			Role: fantasy.MessageRoleAssistant,
			Content: []fantasy.MessagePart{
				fantasy.ReasoningPart{
					Text: "thinking",
					ProviderOptions: fantasy.ProviderOptions{
						fanthropic.Name: &fanthropic.ReasoningOptionMetadata{Signature: "sig-123"},
					},
				},
				fantasy.TextPart{Text: "answer"},
			},
		},
	}
	data, err := json.Marshal(h)
	if err != nil {
		t.Fatal(err)
	}
	var back []fantasy.Message
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	rp, ok := fantasy.AsMessagePart[fantasy.ReasoningPart](back[1].Content[0])
	if !ok {
		t.Fatalf("part 0 = %#v", back[1].Content[0])
	}
	meta, ok := rp.ProviderOptions[fanthropic.Name].(*fanthropic.ReasoningOptionMetadata)
	if !ok || meta.Signature != "sig-123" {
		t.Errorf("signature lost: %#v", rp.ProviderOptions)
	}
}

func TestDropOldToolOutput(t *testing.T) {
	big := strings.Repeat("x", 4000)
	msgs := []fantasy.Message{
		fantasy.NewUserMessage("q"),
		{Role: fantasy.MessageRoleTool, Content: []fantasy.MessagePart{
			fantasy.ToolResultPart{ToolCallID: "1", Output: fantasy.ToolResultOutputContentText{Text: big}},
		}},
		{Role: fantasy.MessageRoleTool, Content: []fantasy.MessagePart{
			fantasy.ToolResultPart{ToolCallID: "2", Output: fantasy.ToolResultOutputContentText{Text: big}},
		}},
	}
	// 900 tokens over a 70% limit of 1400 is about 3600 chars: one result.
	out := dropOldToolOutput(msgs, 2300, 2000, map[string]bool{})
	got := toolResultTexts(t, out)
	if got[0] != droppedOutput || got[1] != big {
		t.Errorf("want only the oldest dropped, got lens %d,%d", len(got[0]), len(got[1]))
	}
	if toolResultTexts(t, msgs)[0] != big {
		t.Error("input modified")
	}
	if under := dropOldToolOutput(msgs, 1000, 2000, map[string]bool{}); toolResultTexts(t, under)[0] != big {
		t.Error("dropped output while under the limit")
	}
}

// A step that was trimmed under the limit reports a small context, but
// fantasy rebuilds the next step from the untrimmed messages: the dropped
// output must stay dropped there and in the stored history.
func TestTrimmingSticksAcrossSteps(t *testing.T) {
	m := agenttest.New(
		// read, not glob: glob needs ripgrep, and without it the result is an
		// error, which trimming leaves alone.
		agenttest.Step{ToolCalls: []agenttest.ToolCall{{ID: "c1", Name: "read", Input: `{"path":"session.go","limit":20}`}}, Usage: fantasy.Usage{InputTokens: 100}},
		agenttest.Step{ToolCalls: []agenttest.ToolCall{{ID: "c2", Name: "read", Input: `{"path":"session.go","limit":20}`}}, Usage: fantasy.Usage{InputTokens: 900}},
		agenttest.Step{ToolCalls: []agenttest.ToolCall{{ID: "c3", Name: "read", Input: `{"path":"session.go","limit":20}`}}, Usage: fantasy.Usage{InputTokens: 300}},
		agenttest.Step{Text: "done", Usage: fantasy.Usage{InputTokens: 300}},
	)
	s := newTestSession(m, tools.HeadlessDefs)
	s.cfg.ContextWindow = 1000

	collect(t, s.Run(context.Background(), "go"), nil, nil)

	calls := m.Calls()
	if len(calls) != 4 {
		t.Fatalf("calls = %d", len(calls))
	}
	// Step 3 follows a 900-token step over the 700 limit: c1 is dropped.
	// Step 4 follows a 300-token step: c1 must still be dropped.
	for _, n := range []int{2, 3} {
		if got := resultFor(calls[n].Prompt, "c1"); got != droppedOutput {
			t.Errorf("call %d: c1 output = %q, want dropped", n+1, got)
		}
	}
	if got := resultFor(s.History(), "c1"); got != droppedOutput {
		t.Errorf("history: c1 output = %q, want dropped", got)
	}
	if got := resultFor(s.History(), "c3"); got == droppedOutput {
		t.Error("history: c3 dropped though never over the limit after it")
	}
}

func resultFor(msgs []fantasy.Message, id string) string {
	for _, m := range msgs {
		for _, p := range m.Content {
			if tr, ok := fantasy.AsMessagePart[fantasy.ToolResultPart](p); ok && tr.ToolCallID == id {
				if o, ok := tr.Output.(fantasy.ToolResultOutputContentText); ok {
					return o.Text
				}
				return "<non-text>"
			}
		}
	}
	return "<missing>"
}

// Esc mid-run then a new prompt: the new run must not start until the
// cancelled one has stopped writing history.
func TestNewRunWaitsForCancelledRun(t *testing.T) {
	m := agenttest.New(agenttest.Step{Block: true}, agenttest.Step{Text: "second"})
	s := newTestSession(m, tools.HeadlessDefs)

	ctx, cancel := context.WithCancel(context.Background())
	first := s.Run(ctx, "first")
	// Wait until the first run is inside the model call.
	for len(m.Calls()) == 0 {
		time.Sleep(time.Millisecond)
	}
	cancel()
	second := s.Run(context.Background(), "second prompt")
	collect(t, second, nil, nil)
	collect(t, first, nil, nil)

	h := s.History()
	var roles []string
	for _, msg := range h {
		roles = append(roles, string(msg.Role))
	}
	if strings.Join(roles, ",") != "user,user,user,assistant" {
		t.Errorf("history roles = %v", roles)
	}
}

// A model stuck calling tools must not keep a capped run going for ever: it
// ends with an error that says why.
func TestRunStopsAtMaxSteps(t *testing.T) {
	var steps []agenttest.Step
	for range 10 {
		steps = append(steps, agenttest.Step{ToolCalls: []agenttest.ToolCall{{ID: "c", Name: "read", Input: `{"path":"session.go","limit":1}`}}})
	}
	m := agenttest.New(steps...)
	s := NewSession(SessionConfig{Model: m, ProviderName: "fake", ModelID: "fake-model", Tools: tools.HeadlessDefs, MaxSteps: 3})

	evs := collect(t, s.Run(context.Background(), "loop"), nil, nil)
	failed, ok := lastEvent(t, evs).(Failed)
	if !ok || !strings.Contains(failed.Err.Error(), "3 steps") {
		t.Fatalf("last = %#v, want a Failed naming the step limit", lastEvent(t, evs))
	}
	if n := len(m.Calls()); n != 3 {
		t.Errorf("model calls = %d, want 3", n)
	}
}

// A run that finishes within the cap is untouched by it.
func TestRunUnderMaxStepsFinishesNormally(t *testing.T) {
	m := agenttest.New(
		agenttest.Step{ToolCalls: []agenttest.ToolCall{{ID: "c", Name: "read", Input: `{"path":"session.go","limit":1}`}}},
		agenttest.Step{Text: "done"},
	)
	s := NewSession(SessionConfig{Model: m, ProviderName: "fake", ModelID: "fake-model", Tools: tools.HeadlessDefs, MaxSteps: 2})
	if done, ok := lastEvent(t, collect(t, s.Run(context.Background(), "q"), nil, nil)).(Done); !ok || done.Text != "done" {
		t.Fatalf("want Done with the reply")
	}
}

// A step reaches the history only when it finishes. The model still has to
// hear about the commands an interrupted one ran, or it may run them again.
func TestRunCancelKeepsWhatRan(t *testing.T) {
	bashCall := func(id, command string) agenttest.ToolCall {
		return agenttest.ToolCall{ID: id, Name: "bash", Input: `{"command":"` + command + `"}`}
	}
	lastText := func(t *testing.T, s *Session) string {
		t.Helper()
		h := s.History()
		tp, _ := fantasy.AsMessagePart[fantasy.TextPart](h[len(h)-1].Content[0])
		return tp.Text
	}

	t.Run("at the next approval", func(t *testing.T) {
		m := agenttest.New(agenttest.Step{ToolCalls: []agenttest.ToolCall{bashCall("1", "echo first"), bashCall("2", "echo second")}})
		s := newTestSession(m, tools.HeadlessDefs)
		cfg := s.Config()
		cfg.NeedsApproval = func(c string) bool { return c == "echo second" }
		s.Configure(cfg)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		for e := range s.Run(ctx, "go") {
			if _, ok := e.(NeedsApproval); ok {
				cancel()
			}
		}
		got := lastText(t, s)
		if !strings.Contains(got, interruptedNote) || !strings.Contains(got, `echo first`+"\n"+`{"stdout":"first\n"`) {
			t.Errorf("the command that ran is missing: %q", got)
		}
		if strings.Contains(got, "echo second") {
			t.Errorf("a command that never ran is listed: %q", got)
		}
	})

	t.Run("while one runs", func(t *testing.T) {
		m := agenttest.New(agenttest.Step{ToolCalls: []agenttest.ToolCall{bashCall("1", "sleep 5"), bashCall("2", "echo second")}})
		s := newTestSession(m, tools.HeadlessDefs)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		for e := range s.Run(ctx, "go") {
			if e, ok := e.(ToolStart); ok && e.ID == "2" {
				time.AfterFunc(200*time.Millisecond, cancel)
			}
		}
		got := lastText(t, s)
		if !strings.Contains(got, "sleep 5\nstopped before it finished") || strings.Contains(got, "echo second") {
			t.Errorf("history ends with %q", got)
		}
	})

	t.Run("not repeated once recorded", func(t *testing.T) {
		m := agenttest.New(
			agenttest.Step{ToolCalls: []agenttest.ToolCall{bashCall("1", "echo first")}},
			agenttest.Step{Err: errors.New("boom")},
		)
		s := newTestSession(m, tools.HeadlessDefs)
		collect(t, s.Run(context.Background(), "go"), nil, nil)
		if got := toolResultTexts(t, s.History()); len(got) != 1 {
			t.Errorf("tool results = %q", got)
		}
		if got := lastText(t, s); strings.Contains(got, ranNote) {
			t.Errorf("a recorded command is listed again: %q", got)
		}
	})
}

func TestRunReportsAReplyThatDidNotFinish(t *testing.T) {
	for reason, want := range map[fantasy.FinishReason]error{
		fantasy.FinishReasonLength:        errTruncated,
		fantasy.FinishReasonContentFilter: errRefused,
	} {
		t.Run(string(reason), func(t *testing.T) {
			m := agenttest.New(
				agenttest.Step{
					Text:      "Let me",
					ToolCalls: []agenttest.ToolCall{{ID: "1", Name: "read", Input: `{"path":"/et`}},
					Finish:    reason,
				},
				agenttest.Step{Text: "hello"},
			)
			s := newTestSession(m, tools.HeadlessDefs)
			evs := collect(t, s.Run(context.Background(), "hi"), nil, nil)
			if f, ok := lastEvent(t, evs).(Failed); !ok || !errors.Is(f.Err, want) {
				t.Errorf("last = %#v, want Failed with %v", lastEvent(t, evs), want)
			}

			// The next message must not carry a call without a result.
			collect(t, s.Run(context.Background(), "go on"), nil, nil)
			for _, msg := range m.Calls()[1].Prompt {
				for _, p := range msg.Content {
					if _, ok := fantasy.AsMessagePart[fantasy.ToolCallPart](p); ok {
						t.Errorf("unanswered tool call sent: %#v", p)
					}
				}
			}
		})
	}
}

func TestRunSaysWhenAReplyIsRetried(t *testing.T) {
	m := agenttest.New(
		agenttest.Step{Err: &fantasy.ProviderError{StatusCode: 529, Message: "overloaded", ResponseHeaders: map[string]string{"retry-after-ms": "1"}}},
		agenttest.Step{Text: "hello"},
	)
	s := newTestSession(m, tools.HeadlessDefs)
	evs := collect(t, s.Run(context.Background(), "hi"), nil, nil)
	if _, ok := evs[0].(Retrying); !ok {
		t.Errorf("first event = %#v", evs[0])
	}
	if d, ok := lastEvent(t, evs).(Done); !ok || d.Text != "hello" {
		t.Errorf("last event = %#v", lastEvent(t, evs))
	}
}
