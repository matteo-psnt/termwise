package agent

import (
	"context"
	"sync"

	"charm.land/fantasy"

	"github.com/matteo-psnt/termwise/internal/provider"
)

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

func (s *Session) contextSize() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastContext
}
