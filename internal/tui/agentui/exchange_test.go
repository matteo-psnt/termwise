package agentui

import "testing"

// A nil exchange log must be a silent no-op — the TUI runs without one when no
// config directory could be resolved.
func TestLogExchangeWithNilLogDoesNotPanic(_ *testing.T) {
	m := Model{}
	m.turn.prompt = "hi"
	m.logExchange("text", "hello", 1, nil)
}
