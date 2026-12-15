package agentui

import "github.com/matteo-psnt/termwise/internal/history"

// logExchange records a completed turn — the prompt that started it and the
// answer it produced — so output quality can be reviewed later. Failures are
// swallowed: a logging problem must never disturb a session.
func (m *Model) logExchange(kind, response string, turns int, tools []string) {
	_ = m.exchanges.Append(history.Exchange{
		Prompt:   m.turnPrompt,
		Kind:     kind,
		Response: response,
		Provider: m.providerName,
		Model:    m.modelID,
		Tools:    tools,
		Turns:    turns,
	})
}
