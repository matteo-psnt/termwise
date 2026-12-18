package provider

// ----------------------------------------------------------------------------
// Shared types
// ----------------------------------------------------------------------------

// Model describes a model available from a provider.
type Model struct {
	ID          string // API identifier, e.g. "claude-haiku-4-5-20251001"
	DisplayName string // human-readable, e.g. "Claude Haiku 4.5"
}

// ----------------------------------------------------------------------------
// Tool types
// ----------------------------------------------------------------------------

// ToolCall is a single tool invocation requested by the model.
type ToolCall struct {
	ID    string         // provider-assigned call ID
	Name  string         // tool name: "bash", "read", "ask", "respond"
	Input map[string]any // parsed JSON input
}

// ToolResult is the result of executing a tool call.
type ToolResult struct {
	ToolCallID string
	Content    string
	IsError    bool
}

// ToolDef describes a tool the model can call.
type ToolDef struct {
	Name        string
	Description string
	InputSchema map[string]any // JSON Schema object
}

// ToolNames returns the tool names in order.
func ToolNames(defs []ToolDef) []string {
	names := make([]string, 0, len(defs))
	for _, def := range defs {
		names = append(names, def.Name)
	}
	return names
}

// Config is the resolved config passed to provider constructors.
// Auth is already resolved — no keychain/env lookups happen inside providers.
type Config struct {
	APIKey  string // resolved API key (empty for providers that need no auth, e.g. ollama)
	Model   string // model ID to use
	BaseURL string // optional override; empty means use provider default
}

// ErrorKind categorises provider errors for the CLI/TUI layer.
type ErrorKind int

const (
	ErrAuth ErrorKind = iota
	ErrRateLimit
	ErrTimeout
	ErrModelNotFound
	ErrInputTooLarge
	ErrProvider // catch-all
)

// Error carries a user-facing reason and an underlying technical error.
type Error struct {
	Kind   ErrorKind
	Reason string // shown to the user
	Err    error  // underlying detail for debugging
}

func (e *Error) Error() string { return e.Reason }
func (e *Error) Unwrap() error { return e.Err }

// NewError is a convenience constructor used by client packages.
func NewError(kind ErrorKind, reason string, err error) *Error {
	return &Error{Kind: kind, Reason: reason, Err: err}
}
