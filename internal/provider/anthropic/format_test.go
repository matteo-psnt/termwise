package anthropic

import (
	"encoding/json"
	"strings"
	"testing"

	sdk "github.com/anthropics/anthropic-sdk-go"

	"github.com/matteo-psnt/termwise/internal/provider"
)

// ---------------------------------------------------------------------------
// Cache breakpoints
// ---------------------------------------------------------------------------

// The breakpoint has to land on whichever block type happens to end the
// conversation, and in the agent loop that is usually a tool result rather than
// text. Each case asserts the block carries the marker, not merely that the
// call did not panic.
func TestMarkCacheBreakpointByTrailingBlockType(t *testing.T) {
	tests := []struct {
		name     string
		messages []provider.Message
		check    func(*testing.T, sdk.ContentBlockParamUnion)
	}{
		{
			name:     "text block",
			messages: []provider.Message{{Role: "user", Content: "hello"}},
			check: func(t *testing.T, b sdk.ContentBlockParamUnion) {
				t.Helper()
				if b.OfText == nil {
					t.Fatalf("expected a text block, got %+v", b)
				}
				if b.OfText.CacheControl.Type != "ephemeral" {
					t.Errorf("text block cache control = %q, want %q", b.OfText.CacheControl.Type, "ephemeral")
				}
			},
		},
		{
			name: "tool result block",
			messages: []provider.Message{
				{Role: "user", Content: "check the repo"},
				{Role: "assistant", ToolCalls: []provider.ToolCall{{ID: "t1", Name: "bash"}}},
				{Role: "user", ToolResults: []provider.ToolResult{{ToolCallID: "t1", Content: "clean"}}},
			},
			check: func(t *testing.T, b sdk.ContentBlockParamUnion) {
				t.Helper()
				if b.OfToolResult == nil {
					t.Fatalf("expected a tool result block, got %+v", b)
				}
				if b.OfToolResult.CacheControl.Type != "ephemeral" {
					t.Errorf("tool result cache control = %q, want %q", b.OfToolResult.CacheControl.Type, "ephemeral")
				}
			},
		},
		{
			name: "tool use block",
			messages: []provider.Message{
				{Role: "user", Content: "check the repo"},
				{Role: "assistant", ToolCalls: []provider.ToolCall{{ID: "t1", Name: "bash", Input: map[string]any{"command": "git status"}}}},
			},
			check: func(t *testing.T, b sdk.ContentBlockParamUnion) {
				t.Helper()
				if b.OfToolUse == nil {
					t.Fatalf("expected a tool use block, got %+v", b)
				}
				if b.OfToolUse.CacheControl.Type != "ephemeral" {
					t.Errorf("tool use cache control = %q, want %q", b.OfToolUse.CacheControl.Type, "ephemeral")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := toMessageParams(tt.messages)
			if err != nil {
				t.Fatalf("toMessageParams: %v", err)
			}
			blocks := out[len(out)-1].Content
			tt.check(t, blocks[len(blocks)-1])
		})
	}
}

// Only the final block carries a marker. A stray breakpoint on an earlier block
// would spend one of the four the API allows and cache a prefix nothing reads.
func TestMarkCacheBreakpointIsTheOnlyOne(t *testing.T) {
	msgs := []provider.Message{
		{Role: "user", Content: "one"},
		{Role: "assistant", Content: "two"},
		{Role: "user", Content: "three"},
	}

	out, err := toMessageParams(msgs)
	if err != nil {
		t.Fatalf("toMessageParams: %v", err)
	}

	params := toParams("claude-haiku-4-5-20251001", "system prompt", out, nil)
	body, err := json.Marshal(params)
	if err != nil {
		t.Fatalf("marshal params: %v", err)
	}
	if got := strings.Count(string(body), `"cache_control"`); got != 1 {
		t.Fatalf("cache_control appears %d times in the request body, want 1:\n%s", got, body)
	}
}

// The marker is worthless if the SDK elides it on the way out, which is exactly
// what `omitzero` would do to a zero-valued CacheControl. This asserts the
// rendered request body — the thing the API actually sees.
func TestCacheBreakpointSurvivesMarshalling(t *testing.T) {
	out, err := toMessageParams([]provider.Message{{Role: "user", Content: "hello"}})
	if err != nil {
		t.Fatalf("toMessageParams: %v", err)
	}

	body, err := json.Marshal(toParams("claude-haiku-4-5-20251001", "", out, nil))
	if err != nil {
		t.Fatalf("marshal params: %v", err)
	}
	if !strings.Contains(string(body), `"cache_control":{"type":"ephemeral"}`) {
		t.Fatalf("request body carries no ephemeral cache_control:\n%s", body)
	}
}

// A message with no text and no tool results produces an empty block slice, and
// indexing that without the guard would panic on a turn the model ends with
// nothing in it.
func TestMarkCacheBreakpointHandlesEmptyInput(t *testing.T) {
	markCacheBreakpoint(nil)
	markCacheBreakpoint([]sdk.MessageParam{})

	msgs := []sdk.MessageParam{{Role: sdk.MessageParamRoleUser}}
	markCacheBreakpoint(msgs)
	if len(msgs[0].Content) != 0 {
		t.Errorf("an empty message grew %d blocks", len(msgs[0].Content))
	}
}

// ---------------------------------------------------------------------------
// Request construction
// ---------------------------------------------------------------------------

func TestToParamsWithEffort(t *testing.T) {
	tests := []struct {
		name          string
		effort        string
		system        string
		wantMaxTokens int64
		wantThinking  bool
		wantSystem    bool
	}{
		{name: "no effort", effort: "", system: "sys", wantMaxTokens: 8096, wantThinking: false, wantSystem: true},
		{name: "effort raises the cap", effort: "high", system: "sys", wantMaxTokens: 16000, wantThinking: true, wantSystem: true},
		{name: "empty system is omitted", effort: "", system: "", wantMaxTokens: 8096, wantThinking: false, wantSystem: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := toParamsWithEffort("model-x", tt.system, nil, nil, tt.effort)

			if p.MaxTokens != tt.wantMaxTokens {
				t.Errorf("MaxTokens = %d, want %d", p.MaxTokens, tt.wantMaxTokens)
			}
			if got := p.Thinking.OfAdaptive != nil; got != tt.wantThinking {
				t.Errorf("adaptive thinking enabled = %v, want %v", got, tt.wantThinking)
			}
			if got := len(p.System) > 0; got != tt.wantSystem {
				t.Errorf("system block present = %v, want %v", got, tt.wantSystem)
			}
			if tt.wantThinking && string(p.OutputConfig.Effort) != tt.effort {
				t.Errorf("effort = %q, want %q", p.OutputConfig.Effort, tt.effort)
			}
		})
	}
}

func TestToMessageParamRejectsUnknownRole(t *testing.T) {
	_, err := toMessageParams([]provider.Message{{Role: "system", Content: "nope"}})
	if err == nil {
		t.Fatal("expected an error for an unknown role, got nil")
	}
	if !strings.Contains(err.Error(), "system") {
		t.Errorf("error %q does not name the offending role", err)
	}
}

// A user turn carrying both text and tool results must render both, in that
// order — the text first, then one block per result.
func TestToUserMessageParamOrdersTextBeforeToolResults(t *testing.T) {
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

	blocks := out[0].Content
	if len(blocks) != 3 {
		t.Fatalf("got %d blocks, want 3", len(blocks))
	}
	if blocks[0].OfText == nil || blocks[0].OfText.Text != "here is what I found" {
		t.Errorf("first block is not the text block: %+v", blocks[0])
	}
	if blocks[1].OfToolResult == nil || blocks[1].OfToolResult.ToolUseID != "a" {
		t.Errorf("second block is not tool result a: %+v", blocks[1])
	}
	if blocks[1].OfToolResult.IsError.Valid() {
		t.Error("non-error tool result should not set is_error at all")
	}
	if blocks[2].OfToolResult == nil || !blocks[2].OfToolResult.IsError.Or(false) {
		t.Errorf("third block should be the errored tool result: %+v", blocks[2])
	}
}

func TestToAssistantMessageParamCarriesTextAndToolCalls(t *testing.T) {
	out, err := toMessageParams([]provider.Message{{
		Role:      "assistant",
		Content:   "let me check",
		ToolCalls: []provider.ToolCall{{ID: "t1", Name: "bash", Input: map[string]any{"command": "ls"}}},
	}})
	if err != nil {
		t.Fatalf("toMessageParams: %v", err)
	}

	blocks := out[0].Content
	if len(blocks) != 2 {
		t.Fatalf("got %d blocks, want 2", len(blocks))
	}
	if blocks[0].OfText == nil || blocks[0].OfText.Text != "let me check" {
		t.Errorf("first block is not the assistant text: %+v", blocks[0])
	}
	use := blocks[1].OfToolUse
	if use == nil {
		t.Fatalf("second block is not a tool use: %+v", blocks[1])
	}
	if use.ID != "t1" || use.Name != "bash" {
		t.Errorf("tool use = (%q, %q), want (%q, %q)", use.ID, use.Name, "t1", "bash")
	}
}

func TestToToolParams(t *testing.T) {
	defs := []provider.ToolDef{{
		Name:        "bash",
		Description: "run a command",
		InputSchema: map[string]any{
			"type":       "object",
			"properties": map[string]any{"command": map[string]any{"type": "string"}},
			"required":   []string{"command"},
		},
	}, {
		Name: "bare", // no description, no schema fields
	}}

	out := toToolParams(defs)
	if len(out) != 2 {
		t.Fatalf("got %d tools, want 2", len(out))
	}

	first := out[0].OfTool
	if first == nil {
		t.Fatalf("first tool is not a plain tool: %+v", out[0])
	}
	if first.Name != "bash" {
		t.Errorf("name = %q, want %q", first.Name, "bash")
	}
	if first.Description.Or("") != "run a command" {
		t.Errorf("description = %q, want %q", first.Description.Or(""), "run a command")
	}
	if got := first.InputSchema.Required; len(got) != 1 || got[0] != "command" {
		t.Errorf("required = %v, want [command]", got)
	}
	if first.InputSchema.Properties == nil {
		t.Error("properties were dropped")
	}

	second := out[1].OfTool
	if second == nil {
		t.Fatalf("second tool is not a plain tool: %+v", out[1])
	}
	if second.Description.Valid() {
		t.Error("a tool with no description should not send an empty one")
	}
}

// required is copied only when it is a []string. A schema written with
// []any — the shape you get back from decoded JSON — is silently dropped, so
// this pins the behaviour rather than letting it change unnoticed.
func TestToToolParamsIgnoresNonStringSliceRequired(t *testing.T) {
	out := toToolParams([]provider.ToolDef{{
		Name:        "x",
		InputSchema: map[string]any{"required": []any{"command"}},
	}})
	if got := out[0].OfTool.InputSchema.Required; got != nil {
		t.Errorf("required = %v, want nil for a non-[]string value", got)
	}
}

// ---------------------------------------------------------------------------
// Response parsing
// ---------------------------------------------------------------------------

func TestFromChatResponse(t *testing.T) {
	msg := &sdk.Message{}
	if err := json.Unmarshal([]byte(`{
		"stop_reason": "tool_use",
		"content": [
			{"type": "text", "text": "checking "},
			{"type": "thinking", "thinking": "ignored"},
			{"type": "text", "text": "the repo"},
			{"type": "tool_use", "id": "t1", "name": "bash", "input": {"command": "git status"}}
		],
		"usage": {
			"input_tokens": 120,
			"output_tokens": 45,
			"cache_read_input_tokens": 2048,
			"cache_creation_input_tokens": 512
		}
	}`), msg); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}

	resp, err := fromChatResponse(msg)
	if err != nil {
		t.Fatalf("fromChatResponse: %v", err)
	}

	// Text blocks concatenate; the thinking block between them is dropped.
	if resp.Content != "checking the repo" {
		t.Errorf("content = %q, want %q", resp.Content, "checking the repo")
	}
	if resp.StopReason != "tool_use" {
		t.Errorf("stop reason = %q, want %q", resp.StopReason, "tool_use")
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
	if resp.CacheReadTokens != 2048 {
		t.Errorf("cache read tokens = %d, want 2048", resp.CacheReadTokens)
	}
	if resp.CacheCreationTokens != 512 {
		t.Errorf("cache creation tokens = %d, want 512", resp.CacheCreationTokens)
	}
}

func TestFromResponseExtractsTextAndUsage(t *testing.T) {
	msg := &sdk.Message{}
	if err := json.Unmarshal([]byte(`{
		"content": [{"type": "text", "text": "hello"}],
		"usage": {"input_tokens": 7, "output_tokens": 3}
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

func TestParseToolInput(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    map[string]any
		wantErr bool
	}{
		{name: "object", raw: `{"command":"ls"}`, want: map[string]any{"command": "ls"}},
		{name: "empty input", raw: ``, want: map[string]any{}},
		{name: "empty object", raw: `{}`, want: map[string]any{}},
		{name: "not an object", raw: `"nope"`, wantErr: true},
		{name: "malformed", raw: `{`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseToolInput([]byte(tt.raw))
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected an error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("parseToolInput: %v", err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
			for k, v := range tt.want {
				if got[k] != v {
					t.Errorf("key %q = %v, want %v", k, got[k], v)
				}
			}
		})
	}
}

// A tool_use block whose input will not decode into a map must fail the whole
// turn rather than reach the agent loop as a call with no arguments.
func TestFromChatResponseFailsOnUndecodableToolInput(t *testing.T) {
	msg := &sdk.Message{}
	if err := json.Unmarshal([]byte(`{
		"content": [{"type": "tool_use", "id": "t1", "name": "bash", "input": "not-an-object"}]
	}`), msg); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}

	if _, err := fromChatResponse(msg); err == nil {
		t.Fatal("expected an error for a non-object tool input, got nil")
	} else if !strings.Contains(err.Error(), "bash") {
		t.Errorf("error %q does not name the offending tool", err)
	}
}

func TestToSingleMessage(t *testing.T) {
	msgs := toSingleMessage("hello")
	if len(msgs) != 1 {
		t.Fatalf("got %d messages, want 1", len(msgs))
	}
	if msgs[0].Role != sdk.MessageParamRoleUser {
		t.Errorf("role = %q, want user", msgs[0].Role)
	}
	if got := msgs[0].Content; len(got) != 1 || got[0].OfText == nil || got[0].OfText.Text != "hello" {
		t.Errorf("content = %+v, want a single text block", got)
	}
}
