package openaicompat

import (
	"encoding/json"
	"testing"

	openai "github.com/openai/openai-go"

	"github.com/matteo-psnt/termwise/internal/provider"
)

// ---------------------------------------------------------------------------
// Request construction
// ---------------------------------------------------------------------------

// The system prompt is prepended as a message rather than carried in a field of
// its own, so it has to land first and exactly once.
func TestToParamsWithEffortPrependsSystem(t *testing.T) {
	msgs := []openai.ChatCompletionMessageParamUnion{openai.UserMessage("hello")}

	p := toParamsWithEffort("gpt-x", "be terse", msgs, nil, "")
	if len(p.Messages) != 2 {
		t.Fatalf("got %d messages, want 2", len(p.Messages))
	}
	if p.Messages[0].OfSystem == nil {
		t.Fatalf("first message is not the system message: %+v", p.Messages[0])
	}
	if got := p.Messages[0].OfSystem.Content.OfString.Or(""); got != "be terse" {
		t.Errorf("system content = %q, want %q", got, "be terse")
	}
	if p.Messages[1].OfUser == nil {
		t.Errorf("second message is not the user message: %+v", p.Messages[1])
	}
}

func TestToParamsWithEffortOmitsEmptySystem(t *testing.T) {
	msgs := []openai.ChatCompletionMessageParamUnion{openai.UserMessage("hello")}

	p := toParamsWithEffort("gpt-x", "", msgs, nil, "")
	if len(p.Messages) != 1 {
		t.Fatalf("got %d messages, want 1", len(p.Messages))
	}
	if p.Messages[0].OfUser == nil {
		t.Errorf("only message is not the user message: %+v", p.Messages[0])
	}
}

func TestToParamsWithEffortSetsReasoningEffort(t *testing.T) {
	if p := toParamsWithEffort("gpt-x", "", nil, nil, "high"); string(p.ReasoningEffort) != "high" {
		t.Errorf("reasoning effort = %q, want %q", p.ReasoningEffort, "high")
	}
	if p := toParams("gpt-x", "", nil, nil); p.ReasoningEffort != "" {
		t.Errorf("reasoning effort = %q, want it unset", p.ReasoningEffort)
	}
}

// ---------------------------------------------------------------------------
// Message translation
// ---------------------------------------------------------------------------

// Unlike Anthropic, where tool results are blocks inside one user message, this
// format needs each result as its own top-level tool message. One internal
// message therefore fans out into several.
func TestToMessageParamsFansOutToolResults(t *testing.T) {
	out, err := toMessageParams([]provider.Message{{
		Role:    "user",
		Content: "here is what I found",
		ToolResults: []provider.ToolResult{
			{ToolCallID: "a", Content: "ok"},
			{ToolCallID: "b", Content: "boom", IsError: true},
		},
	}})
	if err != nil {
		t.Fatalf("toMessageParams: %v", err)
	}

	if len(out) != 3 {
		t.Fatalf("got %d messages, want 3 (one user + two tool)", len(out))
	}
	if out[0].OfUser == nil {
		t.Errorf("first message is not the user text: %+v", out[0])
	}
	for i, wantID := range []string{"a", "b"} {
		msg := out[i+1].OfTool
		if msg == nil {
			t.Fatalf("message %d is not a tool message: %+v", i+1, out[i+1])
		}
		if msg.ToolCallID != wantID {
			t.Errorf("tool message %d call id = %q, want %q", i, msg.ToolCallID, wantID)
		}
	}
}

// IsError has nowhere to go in this format — there is no is_error field on a
// tool message. The error text is the whole signal, and this pins that the
// content survives even though the flag does not.
func TestToMessageParamsKeepsErroredToolResultContent(t *testing.T) {
	out, err := toMessageParams([]provider.Message{{
		Role:        "user",
		ToolResults: []provider.ToolResult{{ToolCallID: "a", Content: "permission denied", IsError: true}},
	}})
	if err != nil {
		t.Fatalf("toMessageParams: %v", err)
	}

	if len(out) != 1 {
		t.Fatalf("got %d messages, want 1", len(out))
	}
	got := out[0].OfTool.Content.OfString.Or("")
	if got != "permission denied" {
		t.Errorf("tool content = %q, want %q", got, "permission denied")
	}
}

func TestToMessageParamsRejectsUnknownRole(t *testing.T) {
	if _, err := toMessageParams([]provider.Message{{Role: "system", Content: "nope"}}); err == nil {
		t.Fatal("expected an error for an unknown role, got nil")
	}
}

// Tool call inputs cross this boundary as a JSON string, so the round trip
// through Marshal has to preserve them exactly.
func TestToAssistantMessageParamEncodesToolCallArguments(t *testing.T) {
	out, err := toMessageParams([]provider.Message{{
		Role:    "assistant",
		Content: "let me check",
		ToolCalls: []provider.ToolCall{{
			ID:    "t1",
			Name:  "bash",
			Input: map[string]any{"command": "git status"},
		}},
	}})
	if err != nil {
		t.Fatalf("toMessageParams: %v", err)
	}

	asst := out[0].OfAssistant
	if asst == nil {
		t.Fatalf("message is not an assistant message: %+v", out[0])
	}
	if got := asst.Content.OfString.Or(""); got != "let me check" {
		t.Errorf("content = %q, want %q", got, "let me check")
	}
	if len(asst.ToolCalls) != 1 {
		t.Fatalf("got %d tool calls, want 1", len(asst.ToolCalls))
	}
	call := asst.ToolCalls[0]
	if call.ID != "t1" || call.Function.Name != "bash" {
		t.Errorf("tool call = (%q, %q), want (t1, bash)", call.ID, call.Function.Name)
	}

	var args map[string]any
	if err := json.Unmarshal([]byte(call.Function.Arguments), &args); err != nil {
		t.Fatalf("tool arguments are not valid JSON: %v", err)
	}
	if args["command"] != "git status" {
		t.Errorf("arguments = %v, want command=git status", args)
	}
}

// An assistant turn with no text must not send an empty string — some
// OpenAI-compatible servers reject a content field that is present but blank.
func TestToAssistantMessageParamOmitsEmptyContent(t *testing.T) {
	out, err := toMessageParams([]provider.Message{{
		Role:      "assistant",
		ToolCalls: []provider.ToolCall{{ID: "t1", Name: "bash", Input: map[string]any{}}},
	}})
	if err != nil {
		t.Fatalf("toMessageParams: %v", err)
	}
	if out[0].OfAssistant.Content.OfString.Valid() {
		t.Error("assistant content should be unset when the turn is tool calls only")
	}
}

func TestToToolParams(t *testing.T) {
	out := toToolParams([]provider.ToolDef{
		{
			Name:        "bash",
			Description: "run a command",
			InputSchema: map[string]any{"type": "object"},
		},
		{Name: "bare"},
	})

	if len(out) != 2 {
		t.Fatalf("got %d tools, want 2", len(out))
	}
	if out[0].Function.Name != "bash" {
		t.Errorf("name = %q, want %q", out[0].Function.Name, "bash")
	}
	if got := out[0].Function.Description.Or(""); got != "run a command" {
		t.Errorf("description = %q, want %q", got, "run a command")
	}
	if out[1].Function.Description.Valid() {
		t.Error("a tool with no description should not send an empty one")
	}
}

// ---------------------------------------------------------------------------
// Response parsing
// ---------------------------------------------------------------------------

func TestFromChatResponse(t *testing.T) {
	msg := &openai.ChatCompletion{}
	if err := json.Unmarshal([]byte(`{
		"choices": [{
			"finish_reason": "tool_calls",
			"message": {
				"role": "assistant",
				"content": "checking the repo",
				"tool_calls": [{
					"id": "t1",
					"type": "function",
					"function": {"name": "bash", "arguments": "{\"command\":\"git status\"}"}
				}]
			}
		}],
		"usage": {
			"prompt_tokens": 120,
			"completion_tokens": 45,
			"prompt_tokens_details": {"cached_tokens": 64}
		}
	}`), msg); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}

	resp, err := fromChatResponse(msg)
	if err != nil {
		t.Fatalf("fromChatResponse: %v", err)
	}

	if resp.Content != "checking the repo" {
		t.Errorf("content = %q, want %q", resp.Content, "checking the repo")
	}
	if resp.StopReason != "tool_calls" {
		t.Errorf("stop reason = %q, want %q", resp.StopReason, "tool_calls")
	}
	if len(resp.ToolCalls) != 1 {
		t.Fatalf("got %d tool calls, want 1", len(resp.ToolCalls))
	}
	tc := resp.ToolCalls[0]
	if tc.ID != "t1" || tc.Name != "bash" || tc.Input["command"] != "git status" {
		t.Errorf("tool call = %+v, want bash/git status with id t1", tc)
	}
	if resp.InputTokens != 120 || resp.OutputTokens != 45 {
		t.Errorf("tokens = (%d, %d), want (120, 45)", resp.InputTokens, resp.OutputTokens)
	}
	// Server-side prefix caching is reported here even though nothing asked for it.
	if resp.CacheReadTokens != 64 {
		t.Errorf("cache read tokens = %d, want 64", resp.CacheReadTokens)
	}
	if resp.CacheCreationTokens != 0 {
		t.Errorf("cache creation tokens = %d, want 0 — this format has no such count", resp.CacheCreationTokens)
	}
}

// A response with no choices must come back as usage-only rather than panicking
// on choices[0]. Some compatible servers do this on a filtered request.
func TestFromChatResponseWithNoChoices(t *testing.T) {
	msg := &openai.ChatCompletion{}
	if err := json.Unmarshal([]byte(`{"choices": [], "usage": {"prompt_tokens": 5, "completion_tokens": 0}}`), msg); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}

	resp, err := fromChatResponse(msg)
	if err != nil {
		t.Fatalf("fromChatResponse: %v", err)
	}
	if resp.Content != "" || len(resp.ToolCalls) != 0 || resp.StopReason != "" {
		t.Errorf("expected an empty response, got %+v", resp)
	}
	if resp.InputTokens != 5 {
		t.Errorf("input tokens = %d, want 5", resp.InputTokens)
	}
}

func TestFromChatResponseFailsOnUndecodableToolArguments(t *testing.T) {
	msg := &openai.ChatCompletion{}
	if err := json.Unmarshal([]byte(`{
		"choices": [{"message": {"role": "assistant", "tool_calls": [{
			"id": "t1", "type": "function",
			"function": {"name": "bash", "arguments": "{not json"}
		}]}}]
	}`), msg); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}

	if _, err := fromChatResponse(msg); err == nil {
		t.Fatal("expected an error for malformed tool arguments, got nil")
	}
}

func TestFromResponseExtractsTextAndUsage(t *testing.T) {
	msg := &openai.ChatCompletion{}
	if err := json.Unmarshal([]byte(`{
		"choices": [{"message": {"role": "assistant", "content": "hello"}}],
		"usage": {"prompt_tokens": 7, "completion_tokens": 3}
	}`), msg); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}

	resp := fromResponse(msg)
	if resp.Content != "hello" {
		t.Errorf("content = %q, want %q", resp.Content, "hello")
	}
	if resp.InputTokens != 7 || resp.OutputTokens != 3 {
		t.Errorf("tokens = (%d, %d), want (7, 3)", resp.InputTokens, resp.OutputTokens)
	}
}

func TestFromResponseWithNoChoices(t *testing.T) {
	msg := &openai.ChatCompletion{}
	if err := json.Unmarshal([]byte(`{"choices": [], "usage": {"prompt_tokens": 1, "completion_tokens": 0}}`), msg); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}
	if got := fromResponse(msg).Content; got != "" {
		t.Errorf("content = %q, want empty", got)
	}
}

func TestParseToolInput(t *testing.T) {
	tests := []struct {
		name    string
		args    string
		wantLen int
		wantErr bool
	}{
		{name: "object", args: `{"command":"ls"}`, wantLen: 1},
		{name: "empty string", args: ``, wantLen: 0},
		{name: "empty object", args: `{}`, wantLen: 0},
		{name: "not an object", args: `"nope"`, wantErr: true},
		{name: "malformed", args: `{`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseToolInput(tt.args)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected an error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("parseToolInput: %v", err)
			}
			if len(got) != tt.wantLen {
				t.Errorf("got %v, want %d keys", got, tt.wantLen)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Model filtering
// ---------------------------------------------------------------------------

func TestFilterModels(t *testing.T) {
	models := []provider.Model{
		{ID: "gpt-5.4-nano"},
		{ID: "o3-mini"},
		{ID: "chatgpt-4o-latest"},
		{ID: "text-embedding-3-small"},
		{ID: "dall-e-3"},
		{ID: "tts-1"},
	}

	got := filterModels("openai", models)
	want := []string{"gpt-5.4-nano", "o3-mini", "chatgpt-4o-latest"}
	if len(got) != len(want) {
		t.Fatalf("got %d models (%v), want %d", len(got), got, len(want))
	}
	for i, id := range want {
		if got[i].ID != id {
			t.Errorf("model %d = %q, want %q", i, got[i].ID, id)
		}
	}
}

// Every other provider serves a curated list already, so filtering it would only
// risk dropping a model the user picked.
func TestFilterModelsLeavesOtherProvidersAlone(t *testing.T) {
	models := []provider.Model{{ID: "llama3.2"}, {ID: "deepseek-chat"}}
	if got := filterModels("ollama", models); len(got) != 2 {
		t.Errorf("got %d models, want both kept", len(got))
	}
}
