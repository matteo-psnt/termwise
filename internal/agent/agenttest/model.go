// Package agenttest provides a scripted fantasy.LanguageModel for tests.
package agenttest

import (
	"context"
	"errors"
	"sync"

	"charm.land/fantasy"
)

// ToolCall is a tool call the scripted model makes.
type ToolCall struct {
	ID, Name, Input string
}

// Step is one scripted model response.
type Step struct {
	Reasoning string
	Text      string
	ToolCalls []ToolCall
	Usage     fantasy.Usage
	// Finish is why the response ended; empty means it ended normally.
	Finish fantasy.FinishReason
	// Err makes the step fail instead of responding.
	Err error
	// Block makes the step wait for its context to end before failing.
	Block bool
}

// Model replays Steps in order, one per Stream or Generate call, and records
// each call it received.
type Model struct {
	mu    sync.Mutex
	steps []Step
	calls []fantasy.Call
}

// New returns a model that replays steps.
func New(steps ...Step) *Model { return &Model{steps: steps} }

// Calls returns every call the model received.
func (m *Model) Calls() []fantasy.Call {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]fantasy.Call(nil), m.calls...)
}

func (m *Model) next(call fantasy.Call) (Step, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, call)
	if len(m.steps) == 0 {
		return Step{}, errors.New("agenttest: no scripted step left")
	}
	s := m.steps[0]
	m.steps = m.steps[1:]
	return s, nil
}

// Generate returns the next step's text.
func (m *Model) Generate(_ context.Context, call fantasy.Call) (*fantasy.Response, error) {
	s, err := m.next(call)
	if err != nil {
		return nil, err
	}
	if s.Err != nil {
		return nil, s.Err
	}
	return &fantasy.Response{
		Content:      fantasy.ResponseContent{fantasy.TextContent{Text: s.Text}},
		FinishReason: fantasy.FinishReasonStop,
		Usage:        s.Usage,
	}, nil
}

// Stream emits the next step as stream parts.
func (m *Model) Stream(ctx context.Context, call fantasy.Call) (fantasy.StreamResponse, error) {
	s, err := m.next(call)
	if err != nil {
		return nil, err
	}
	if s.Err != nil {
		return nil, s.Err
	}
	return func(yield func(fantasy.StreamPart) bool) {
		if s.Block {
			<-ctx.Done()
			yield(fantasy.StreamPart{Type: fantasy.StreamPartTypeError, Error: ctx.Err()})
			return
		}
		parts := []fantasy.StreamPart{}
		if s.Reasoning != "" {
			parts = append(parts,
				fantasy.StreamPart{Type: fantasy.StreamPartTypeReasoningStart, ID: "r"},
				fantasy.StreamPart{Type: fantasy.StreamPartTypeReasoningDelta, ID: "r", Delta: s.Reasoning},
				fantasy.StreamPart{Type: fantasy.StreamPartTypeReasoningEnd, ID: "r"},
			)
		}
		if s.Text != "" {
			parts = append(parts,
				fantasy.StreamPart{Type: fantasy.StreamPartTypeTextStart, ID: "t"},
				fantasy.StreamPart{Type: fantasy.StreamPartTypeTextDelta, ID: "t", Delta: s.Text},
				fantasy.StreamPart{Type: fantasy.StreamPartTypeTextEnd, ID: "t"},
			)
		}
		for _, tc := range s.ToolCalls {
			parts = append(parts, fantasy.StreamPart{
				Type: fantasy.StreamPartTypeToolCall, ID: tc.ID, ToolCallName: tc.Name, ToolCallInput: tc.Input,
			})
		}
		finish := fantasy.FinishReasonStop
		if len(s.ToolCalls) > 0 {
			finish = fantasy.FinishReasonToolCalls
		}
		if s.Finish != "" {
			finish = s.Finish
		}
		parts = append(parts, fantasy.StreamPart{Type: fantasy.StreamPartTypeFinish, FinishReason: finish, Usage: s.Usage})
		for _, p := range parts {
			if !yield(p) {
				return
			}
		}
	}, nil
}

// GenerateObject is not supported.
func (*Model) GenerateObject(context.Context, fantasy.ObjectCall) (*fantasy.ObjectResponse, error) {
	return nil, errors.New("agenttest: GenerateObject not supported")
}

// StreamObject is not supported.
func (*Model) StreamObject(context.Context, fantasy.ObjectCall) (fantasy.ObjectStreamResponse, error) {
	return nil, errors.New("agenttest: StreamObject not supported")
}

// Provider names the fake provider.
func (*Model) Provider() string { return "fake" }

// Model names the fake model.
func (*Model) Model() string { return "fake-model" }
