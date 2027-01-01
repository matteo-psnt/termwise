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

// SessionConfig is everything a Session needs to talk to a model.
type SessionConfig struct {
	Model         fantasy.LanguageModel
	ProviderName  string
	ModelID       string
	System        string
	Tools         []provider.ToolDef
	Effort        string
	ContextWindow int

	// NeedsApproval reports whether a bash command must be approved before
	// it runs. Nil means every command runs.
	NeedsApproval func(command string) bool

	// MaxSteps caps the model round-trips in one run; 0 means no cap. A
	// run with no one watching needs one, or a model stuck calling tools
	// never lets it end.
	MaxSteps int
}

// Session is one conversation with the model. It owns the message history
// and turns each Run into a stream of Events.
type Session struct {
	// runMu is held for the whole of a run, so a new run waits for a
	// cancelled one to finish unwinding before it touches the history.
	runMu sync.Mutex

	mu      sync.Mutex
	cfg     SessionConfig
	history []fantasy.Message
	// lastContext is the context size the previous request reported, used to
	// decide when old tool output has to be dropped.
	lastContext int
}

// NewSession creates a session with an empty history.
func NewSession(cfg SessionConfig) *Session {
	return &Session{cfg: cfg}
}

// Configure replaces the model settings, keeping the history. A run already
// in progress keeps the settings it started with.
func (s *Session) Configure(cfg SessionConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg = cfg
}

// Config returns the current settings.
func (s *Session) Config() SessionConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

// History returns a copy of the conversation so far.
func (s *Session) History() []fantasy.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]fantasy.Message(nil), s.history...)
}

// SetHistory replaces the conversation, e.g. when resuming a saved session.
func (s *Session) SetHistory(h []fantasy.Message) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.history = append([]fantasy.Message(nil), h...)
	s.lastContext = 0
}

// Run sends prompt and streams what happens until the model stops, proposes
// a command, fails, or ctx is cancelled. The channel is closed when the run
// is over; history is updated one finished step at a time, so a cancelled
// run leaves a history that can be continued.
func (s *Session) Run(ctx context.Context, prompt string) <-chan Event {
	ch := make(chan Event, 64)
	go s.run(ctx, prompt, ch)
	return ch
}

func (s *Session) run(ctx context.Context, prompt string, ch chan<- Event) {
	defer close(ch)
	s.runMu.Lock()
	defer s.runMu.Unlock()
	emit := func(e Event) bool {
		select {
		case ch <- e:
			return true
		case <-ctx.Done():
			return false
		}
	}

	s.mu.Lock()
	cfg := s.cfg
	s.history = append(s.history, fantasy.NewUserMessage(prompt))
	dropped := map[string]bool{}
	s.history = dropOldToolOutput(s.history, s.lastContext, cfg.ContextWindow, dropped)
	history := append([]fantasy.Message(nil), s.history...)
	s.mu.Unlock()

	rs := &runState{cfg: cfg, emit: emit}
	opts := provider.Options(cfg.ProviderName, cfg.ModelID, cfg.Effort)
	agentOpts := []fantasy.AgentOption{
		fantasy.WithSystemPrompt(cfg.System),
		fantasy.WithTools(rs.tools()...),
	}
	if opts.MaxRetries != nil {
		agentOpts = append(agentOpts, fantasy.WithMaxRetries(*opts.MaxRetries))
	}
	if opts.MaxOutputTokens > 0 {
		agentOpts = append(agentOpts, fantasy.WithMaxOutputTokens(opts.MaxOutputTokens))
	}
	if len(opts.ProviderOptions) > 0 {
		agentOpts = append(agentOpts, fantasy.WithProviderOptions(opts.ProviderOptions))
	}
	ag := fantasy.NewAgent(cfg.Model, agentOpts...)

	var (
		turns     int
		toolNames []string
	)
	var stopWhen []fantasy.StopCondition
	if cfg.MaxSteps > 0 {
		stopWhen = append(stopWhen, fantasy.StepCountIs(cfg.MaxSteps))
	}
	result, err := ag.Stream(ctx, fantasy.AgentStreamCall{
		Messages: history,
		StopWhen: stopWhen,
		PrepareStep: func(ctx context.Context, o fantasy.PrepareStepFunctionOptions) (context.Context, fantasy.PrepareStepResult, error) {
			// fantasy rebuilds each step from untrimmed messages, so output
			// dropped in an earlier step is dropped again here (by call ID)
			// before checking whether more has to go.
			msgs := o.Messages
			if o.StepNumber > 0 {
				msgs = dropOldToolOutput(msgs, s.contextSize(), cfg.ContextWindow, dropped)
			}
			return ctx, fantasy.PrepareStepResult{Messages: provider.MarkCache(cfg.ProviderName, msgs)}, nil
		},
		OnRetry: func(*fantasy.ProviderError, time.Duration) { emit(Retrying{}) },
		OnTextDelta: func(_, text string) error {
			emit(TextDelta{Text: text})
			return nil
		},
		OnReasoningDelta: func(_, text string) error {
			emit(ThinkingDelta{Text: text})
			return nil
		},
		OnReasoningEnd: func(string, fantasy.ReasoningContent) error {
			emit(ThinkingDone{})
			return nil
		},
		OnToolCall: func(tc fantasy.ToolCallContent) error {
			toolNames = append(toolNames, tc.ToolName)
			emit(ToolStart{ID: tc.ToolCallID, Name: tc.ToolName, Detail: toolDetail(tc)})
			return nil
		},
		OnToolResult: func(r fantasy.ToolResultContent) error {
			out, isErr := resultText(r)
			emit(ToolEnd{ID: r.ToolCallID, Name: r.ToolName, Output: displayResult(r.ToolName, out), IsError: isErr})
			return nil
		},
		OnStepFinish: func(step fantasy.StepResult) error {
			turns++
			u := step.Usage
			used := int(u.InputTokens + u.CacheReadTokens + u.CacheCreationTokens)
			s.mu.Lock()
			s.history = append(s.history, answeredOnly(step)...)
			s.history = dropOldToolOutput(s.history, 0, 0, dropped)
			s.lastContext = used
			s.mu.Unlock()
			rs.takeRan() // their results are in the history now
			emit(Usage{
				Input:         int(u.InputTokens),
				Output:        int(u.OutputTokens),
				CacheRead:     int(u.CacheReadTokens),
				CacheWrite:    int(u.CacheCreationTokens),
				ContextTokens: used,
			})
			return nil
		},
	})
	if err != nil {
		cancelled := errors.Is(err, context.Canceled) || ctx.Err() != nil
		var notes []string
		if cancelled {
			// The prompt stays in the history with no reply. Without a note
			// the model reads it as still open and answers it alongside the
			// next prompt.
			notes = append(notes, interruptedNote)
		}
		if ran := rs.takeRan(); len(ran) > 0 {
			notes = append(append(notes, ranNote), ran...)
		}
		if len(notes) > 0 {
			s.mu.Lock()
			s.history = append(s.history, fantasy.NewUserMessage(strings.Join(notes, "\n\n")))
			s.mu.Unlock()
		}
		if cancelled {
			return
		}
		emit(Failed{Err: provider.Explain(cfg.ProviderName, cfg.ModelID, err)})
		return
	}

	done := Done{Proposal: rs.proposal, Turns: turns, Tools: toolNames}
	if result != nil && len(result.Steps) > 0 {
		last := result.Steps[len(result.Steps)-1]
		if cfg.MaxSteps > 0 && len(result.Steps) >= cfg.MaxSteps && rs.proposal == "" && len(last.Content.ToolCalls()) > 0 {
			emit(Failed{Err: fmt.Errorf("stopped after %d steps: the model was still calling tools", cfg.MaxSteps)})
			return
		}
		switch last.FinishReason {
		case fantasy.FinishReasonLength:
			emit(Failed{Err: errTruncated})
			return
		case fantasy.FinishReasonContentFilter:
			emit(Failed{Err: errRefused})
			return
		}
		done.Text = last.Content.Text()
	}
	emit(done)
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

func (s *Session) contextSize() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastContext
}
