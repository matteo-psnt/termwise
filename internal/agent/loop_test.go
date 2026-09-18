package agent

import (
	"context"
	"testing"

	"github.com/matteo-psnt/termwise/internal/agent/tools"
	"github.com/matteo-psnt/termwise/internal/provider"
)

func never(string) bool  { return false }
func always(string) bool { return true }

func bashCall(id, command string) provider.ToolCall {
	return provider.ToolCall{ID: id, Name: tools.BashDef.Name, Input: map[string]any{"command": command}}
}

// NextToolStep walks a turn's tool calls until something needs the caller's
// attention. A gated command the allowlist clears runs on the spot.
func TestNextToolStepAutoRunsClearedBash(t *testing.T) {
	step := NextToolStep(context.Background(), []provider.ToolCall{bashCall("1", "echo hi")}, nil, never)

	if step.Kind != ToolStepExecuted {
		t.Fatalf("kind = %v, want ToolStepExecuted", step.Kind)
	}
	if !step.AutoAccepted {
		t.Error("a command that cleared the gate should be marked auto-accepted")
	}
	if len(step.Collected) != 1 {
		t.Fatalf("got %d collected results, want 1", len(step.Collected))
	}
	if step.Collected[0].ToolCallID != "1" {
		t.Errorf("result is for call %q, want %q", step.Collected[0].ToolCallID, "1")
	}
}

// The same call, gated, must come back untouched — nothing executed, the call
// handed to the caller to approve.
func TestNextToolStepPausesGatedBash(t *testing.T) {
	step := NextToolStep(context.Background(), []provider.ToolCall{bashCall("1", "rm -rf /")}, nil, always)

	if step.Kind != ToolStepNeedsApproval {
		t.Fatalf("kind = %v, want ToolStepNeedsApproval", step.Kind)
	}
	if step.Command != "rm -rf /" {
		t.Errorf("command = %q, want %q", step.Command, "rm -rf /")
	}
	if len(step.Collected) != 0 {
		t.Errorf("a gated command must not produce a result before approval, got %v", step.Collected)
	}
}

// Everything after the paused call has to survive in Remaining, or the rest of
// the turn is silently dropped once the user approves.
func TestNextToolStepKeepsLaterCallsWhenPausing(t *testing.T) {
	calls := []provider.ToolCall{
		bashCall("1", "rm -rf /"),
		bashCall("2", "ls"),
		bashCall("3", "pwd"),
	}

	step := NextToolStep(context.Background(), calls, nil, always)

	if step.Kind != ToolStepNeedsApproval {
		t.Fatalf("kind = %v, want ToolStepNeedsApproval", step.Kind)
	}
	if len(step.Remaining) != 2 {
		t.Fatalf("got %d remaining calls, want 2", len(step.Remaining))
	}
	if step.Remaining[0].ID != "2" || step.Remaining[1].ID != "3" {
		t.Errorf("remaining = %q, %q; want 2, 3", step.Remaining[0].ID, step.Remaining[1].ID)
	}
}

func TestNextToolStepRespond(t *testing.T) {
	call := provider.ToolCall{ID: "1", Name: tools.CommandDef.Name, Input: map[string]any{"content": "git status"}}

	step := NextToolStep(context.Background(), []provider.ToolCall{call}, nil, never)

	if step.Kind != ToolStepRespond {
		t.Fatalf("kind = %v, want ToolStepRespond", step.Kind)
	}
	if step.Content != "git status" {
		t.Errorf("content = %q, want %q", step.Content, "git status")
	}
	// The respond call still needs a result, or the transcript has a tool_use
	// with no matching tool_result.
	if len(step.Collected) != 1 || step.Collected[0].ToolCallID != "1" {
		t.Errorf("collected = %v, want one result for call 1", step.Collected)
	}
}

func TestNextToolStepAsk(t *testing.T) {
	call := provider.ToolCall{ID: "1", Name: tools.AskDef.Name, Input: map[string]any{
		"question": "which one?",
		"options":  []any{"a", "b"},
	}}

	step := NextToolStep(context.Background(), []provider.ToolCall{call}, nil, never)

	if step.Kind != ToolStepAsk {
		t.Fatalf("kind = %v, want ToolStepAsk", step.Kind)
	}
	if step.Question != "which one?" {
		t.Errorf("question = %q, want %q", step.Question, "which one?")
	}
	if len(step.Options) != 2 {
		t.Errorf("options = %v, want two", step.Options)
	}
}

func TestNextToolStepDoneWhenNothingLeft(t *testing.T) {
	collected := []provider.ToolResult{{ToolCallID: "1", Content: "ok"}}

	step := NextToolStep(context.Background(), nil, collected, never)

	if step.Kind != ToolStepDone {
		t.Fatalf("kind = %v, want ToolStepDone", step.Kind)
	}
	if len(step.Collected) != 1 {
		t.Errorf("collected = %v, want the results carried through", step.Collected)
	}
}

// An unknown tool name must come back to the model as an error result rather
// than stalling the turn — otherwise a hallucinated tool deadlocks the loop.
func TestNextToolStepReportsUnknownToolAndContinues(t *testing.T) {
	calls := []provider.ToolCall{
		{ID: "1", Name: "teleport"},
		bashCall("2", "echo hi"),
	}

	step := NextToolStep(context.Background(), calls, nil, never)

	if step.Kind != ToolStepExecuted {
		t.Fatalf("kind = %v, want the loop to carry on to the next call", step.Kind)
	}
	if len(step.Collected) != 2 {
		t.Fatalf("got %d collected results, want 2 (the error plus the bash result)", len(step.Collected))
	}
	unknown := step.Collected[0]
	if !unknown.IsError {
		t.Error("the unknown tool result should be flagged as an error")
	}
	if unknown.ToolCallID != "1" {
		t.Errorf("error result is for call %q, want %q", unknown.ToolCallID, "1")
	}
}
