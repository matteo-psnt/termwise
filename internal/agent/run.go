package agent

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"charm.land/fantasy"

	"github.com/matteo-psnt/termwise/internal/provider"
)

// interruptedNote follows a prompt whose run was cancelled.
const interruptedNote = "[The user interrupted this request. Do not continue it unless asked again.]"

// ranNote introduces the commands an unfinished step had already run.
const ranNote = "[These commands had already run:]"

var errRefused = errors.New("the model declined this request")

// runState is one run: the glue between fantasy's tool calls and callbacks and
// the session's event stream. Approval, ask and the proposed command all go
// through it.
type runState struct {
	session *Session
	cfg     SessionConfig // the settings the run started with
	emit    func(Event) bool

	// dropped holds the calls whose old output was dropped from the history.
	dropped   map[string]bool
	turns     int
	toolNames []string

	mu       sync.Mutex
	proposal string
	// ran describes the commands run in the step under way. The history only
	// gets a step once it finishes, so a run that ends before then would
	// leave the model unaware of what they changed.
	ran []string
}

func (s *Session) run(ctx context.Context, prompt string, ch chan<- Event) {
	defer close(ch)
	s.runMu.Lock()
	defer s.runMu.Unlock()
	rs := &runState{
		session: s,
		dropped: map[string]bool{},
		emit: func(e Event) bool {
			select {
			case ch <- e:
				return true
			case <-ctx.Done():
				return false
			}
		},
	}
	history := rs.start(prompt)
	result, err := fantasy.NewAgent(rs.cfg.Model, rs.agentOptions()...).Stream(ctx, rs.call(history))
	if err != nil {
		rs.fail(ctx, err)
		return
	}
	rs.emit(rs.outcome(result))
}

// start fixes the run's settings, adds the prompt to the history and returns
// what to send.
func (rs *runState) start(prompt string) []fantasy.Message {
	s := rs.session
	s.mu.Lock()
	defer s.mu.Unlock()
	rs.cfg = s.cfg
	s.history = append(s.history, fantasy.NewUserMessage(prompt))
	s.history = dropOldToolOutput(s.history, s.lastContext, rs.cfg.ContextWindow, rs.dropped)
	return append([]fantasy.Message(nil), s.history...)
}

func (rs *runState) agentOptions() []fantasy.AgentOption {
	out := []fantasy.AgentOption{
		fantasy.WithSystemPrompt(rs.cfg.System),
		fantasy.WithTools(rs.tools()...),
	}
	opts := provider.Options(rs.cfg.ProviderName, rs.cfg.ModelID, rs.cfg.Effort)
	if opts.MaxRetries != nil {
		out = append(out, fantasy.WithMaxRetries(*opts.MaxRetries))
	}
	if opts.MaxOutputTokens > 0 {
		out = append(out, fantasy.WithMaxOutputTokens(opts.MaxOutputTokens))
	}
	if len(opts.ProviderOptions) > 0 {
		out = append(out, fantasy.WithProviderOptions(opts.ProviderOptions))
	}
	return out
}

// call is the request for the whole run, with callbacks that turn what happens
// into events.
func (rs *runState) call(history []fantasy.Message) fantasy.AgentStreamCall {
	var stopWhen []fantasy.StopCondition
	if rs.cfg.MaxSteps > 0 {
		stopWhen = append(stopWhen, fantasy.StepCountIs(rs.cfg.MaxSteps))
	}
	return fantasy.AgentStreamCall{
		Messages:    history,
		StopWhen:    stopWhen,
		PrepareStep: rs.prepareStep,
		OnRetry:     func(*fantasy.ProviderError, time.Duration) { rs.emit(Retrying{}) },
		OnTextDelta: func(_, text string) error {
			rs.emit(TextDelta{Text: text})
			return nil
		},
		OnReasoningDelta: func(_, text string) error {
			rs.emit(ThinkingDelta{Text: text})
			return nil
		},
		OnReasoningEnd: func(string, fantasy.ReasoningContent) error {
			rs.emit(ThinkingDone{})
			return nil
		},
		OnToolCall: func(tc fantasy.ToolCallContent) error {
			rs.toolNames = append(rs.toolNames, tc.ToolName)
			rs.emit(ToolStart{ID: tc.ToolCallID, Name: tc.ToolName, Detail: toolDetail(tc)})
			return nil
		},
		OnToolResult: func(r fantasy.ToolResultContent) error {
			out, isErr := resultText(r)
			rs.emit(ToolEnd{ID: r.ToolCallID, Name: r.ToolName, Output: displayResult(r.ToolName, out), IsError: isErr})
			return nil
		},
		OnStepFinish: rs.finishStep,
	}
}

func (rs *runState) prepareStep(ctx context.Context, o fantasy.PrepareStepFunctionOptions) (context.Context, fantasy.PrepareStepResult, error) {
	// fantasy rebuilds each step from untrimmed messages, so output dropped in
	// an earlier step is dropped again here (by call ID) before checking
	// whether more has to go.
	msgs := o.Messages
	if o.StepNumber > 0 {
		msgs = dropOldToolOutput(msgs, rs.session.contextSize(), rs.cfg.ContextWindow, rs.dropped)
	}
	return ctx, fantasy.PrepareStepResult{Messages: provider.MarkCache(rs.cfg.ProviderName, msgs)}, nil
}

// finishStep puts a finished step in the history.
func (rs *runState) finishStep(step fantasy.StepResult) error {
	rs.turns++
	u := step.Usage
	used := int(u.InputTokens + u.CacheReadTokens + u.CacheCreationTokens)
	s := rs.session
	s.mu.Lock()
	s.history = append(s.history, answeredOnly(step)...)
	s.history = dropOldToolOutput(s.history, 0, 0, rs.dropped)
	s.lastContext = used
	s.mu.Unlock()
	rs.takeRan() // their results are in the history now
	rs.emit(Usage{
		Input:         int(u.InputTokens),
		Output:        int(u.OutputTokens),
		CacheRead:     int(u.CacheReadTokens),
		CacheWrite:    int(u.CacheCreationTokens),
		ContextTokens: used,
	})
	return nil
}

// takeRan returns the commands run since it was last called.
func (rs *runState) takeRan() []string {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	ran := rs.ran
	rs.ran = nil
	return ran
}

// fail ends a run that was cancelled or broke, leaving notes in the history
// about what the unfinished step did.
func (rs *runState) fail(ctx context.Context, err error) {
	cancelled := errors.Is(err, context.Canceled) || ctx.Err() != nil
	var notes []string
	if cancelled {
		// The prompt stays in the history with no reply. Without a note the
		// model reads it as still open and answers it alongside the next
		// prompt.
		notes = append(notes, interruptedNote)
	}
	if ran := rs.takeRan(); len(ran) > 0 {
		notes = append(append(notes, ranNote), ran...)
	}
	if len(notes) > 0 {
		s := rs.session
		s.mu.Lock()
		s.history = append(s.history, fantasy.NewUserMessage(strings.Join(notes, "\n\n")))
		s.mu.Unlock()
	}
	if !cancelled {
		rs.emit(Failed{Err: provider.Explain(rs.cfg.ProviderName, rs.cfg.ModelID, err)})
	}
}

// outcome is the event a run that reached its end closes with.
func (rs *runState) outcome(result *fantasy.AgentResult) Event {
	done := Done{Proposal: rs.proposal, Turns: rs.turns, Tools: rs.toolNames}
	if result == nil || len(result.Steps) == 0 {
		return done
	}
	last := result.Steps[len(result.Steps)-1]
	if limit := rs.cfg.MaxSteps; limit > 0 && len(result.Steps) >= limit && rs.proposal == "" && len(last.Content.ToolCalls()) > 0 {
		return Failed{Err: fmt.Errorf("stopped after %d steps: the model was still calling tools", limit)}
	}
	switch last.FinishReason {
	case fantasy.FinishReasonLength:
		return Failed{Err: errTruncated}
	case fantasy.FinishReasonContentFilter:
		return Failed{Err: errRefused}
	}
	done.Text = last.Content.Text()
	return done
}

// answeredOnly returns a step's messages without the tool calls that never
// ran: a reply that is cut off keeps its calls, and providers reject a history
// with a call that has no result.
func answeredOnly(step fantasy.StepResult) []fantasy.Message {
	answered := map[string]bool{}
	for _, r := range step.Content.ToolResults() {
		answered[r.ToolCallID] = true
	}
	var out []fantasy.Message
	for _, msg := range step.Messages {
		msg.Content = slices.DeleteFunc(slices.Clone(msg.Content), func(p fantasy.MessagePart) bool {
			tc, ok := fantasy.AsMessagePart[fantasy.ToolCallPart](p)
			return ok && !answered[tc.ToolCallID]
		})
		if len(msg.Content) > 0 {
			out = append(out, msg)
		}
	}
	return out
}
