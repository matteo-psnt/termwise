package agent

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/matteo-psnt/termwise/internal/agent/tools"
	"github.com/matteo-psnt/termwise/internal/provider"
)

type fakeAgentClient struct {
	chatFn func(context.Context, provider.ChatRequest) (*provider.ChatResponse, error)
}

func (fakeAgentClient) Name() string { return "fake" }

func (fakeAgentClient) ListModels(context.Context) ([]provider.Model, error) { return nil, nil }

func (fakeAgentClient) Complete(context.Context, provider.CompleteRequest) (*provider.CompleteResponse, error) {
	return nil, nil
}

func (f fakeAgentClient) Chat(ctx context.Context, req provider.ChatRequest) (*provider.ChatResponse, error) {
	return f.chatFn(ctx, req)
}

// scripted returns a client that replies with each response in turn, so a test
// can drive a multi-turn loop and inspect what the loop sent back.
func scripted(t *testing.T, responses ...*provider.ChatResponse) (*fakeAgentClient, *[]provider.ChatRequest) {
	t.Helper()
	var seen []provider.ChatRequest
	turn := 0
	client := &fakeAgentClient{
		chatFn: func(_ context.Context, req provider.ChatRequest) (*provider.ChatResponse, error) {
			seen = append(seen, req)
			if turn >= len(responses) {
				t.Fatalf("the loop made %d calls but only %d were scripted", turn+1, len(responses))
			}
			resp := responses[turn]
			turn++
			return resp, nil
		},
	}
	return client, &seen
}

func TestRunHeadlessReturnsBareText(t *testing.T) {
	client, seen := scripted(t, &provider.ChatResponse{Content: "  the answer  "})

	out, err := RunHeadless(context.Background(), HeadlessConfig{
		Client: client,
		Model:  "m",
		Prompt: "a question",
	})
	if err != nil {
		t.Fatalf("RunHeadless: %v", err)
	}
	if out.Type != "text" || out.Content != "the answer" {
		t.Errorf("output = %+v, want trimmed text %q", out, "the answer")
	}
	if len(*seen) != 1 {
		t.Fatalf("made %d requests, want 1", len(*seen))
	}
	if got := (*seen)[0].Messages; len(got) != 1 || got[0].Content != "a question" {
		t.Errorf("first request messages = %+v, want the prompt alone", got)
	}
}

// A turn with no tool calls and nothing to say is a failed run, not an empty
// success — `tw ask` would otherwise print nothing and exit 0.
func TestRunHeadlessRejectsEmptyFinalResponse(t *testing.T) {
	client, _ := scripted(t, &provider.ChatResponse{Content: "   "})

	if _, err := RunHeadless(context.Background(), HeadlessConfig{Client: client, Prompt: "q"}); err == nil {
		t.Fatal("expected an error for an empty final response, got nil")
	}
}

func TestRunHeadlessSurfacesClientError(t *testing.T) {
	wantErr := errors.New("network down")
	client := &fakeAgentClient{
		chatFn: func(context.Context, provider.ChatRequest) (*provider.ChatResponse, error) {
			return nil, wantErr
		},
	}

	_, err := RunHeadless(context.Background(), HeadlessConfig{Client: client, Prompt: "q"})
	if !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want it to wrap %v", err, wantErr)
	}
}

func TestRunHeadlessReturnsCommandFromRespondTool(t *testing.T) {
	client, _ := scripted(t, &provider.ChatResponse{
		ToolCalls: []provider.ToolCall{{
			ID:    "1",
			Name:  tools.CommandDef.Name,
			Input: map[string]any{"content": "  git status  "},
		}},
	})

	out, err := RunHeadless(context.Background(), HeadlessConfig{Client: client, Prompt: "q"})
	if err != nil {
		t.Fatalf("RunHeadless: %v", err)
	}
	if out.Type != "command" || out.Content != "git status" {
		t.Errorf("output = %+v, want the trimmed command", out)
	}
}

// The loop has to feed tool results back as a new user turn and keep the
// assistant's own tool_use turn in the transcript, or the next request is
// missing the call the results answer.
func TestRunHeadlessFeedsToolResultsBackToModel(t *testing.T) {
	client, seen := scripted(t,
		&provider.ChatResponse{
			Content:   "checking",
			ToolCalls: []provider.ToolCall{bashCall("1", "echo hi")},
		},
		&provider.ChatResponse{Content: "done"},
	)

	out, err := RunHeadless(context.Background(), HeadlessConfig{
		Client:        client,
		Prompt:        "q",
		NeedsApproval: never,
	})
	if err != nil {
		t.Fatalf("RunHeadless: %v", err)
	}
	if out.Content != "done" {
		t.Errorf("output = %q, want %q", out.Content, "done")
	}

	if len(*seen) != 2 {
		t.Fatalf("made %d requests, want 2", len(*seen))
	}
	second := (*seen)[1].Messages
	if len(second) != 3 {
		t.Fatalf("second request carried %d messages, want 3", len(second))
	}
	if second[1].Role != "assistant" || len(second[1].ToolCalls) != 1 {
		t.Errorf("second message = %+v, want the assistant tool_use turn", second[1])
	}
	if second[2].Role != "user" || len(second[2].ToolResults) != 1 {
		t.Fatalf("third message = %+v, want the tool results turn", second[2])
	}
	if got := second[2].ToolResults[0].ToolCallID; got != "1" {
		t.Errorf("tool result answers call %q, want %q", got, "1")
	}
}

// With no approval handler wired up, a gated command must come back to the
// model as an error result. Returning nothing would hang the loop.
func TestRunHeadlessWithoutApprovalHandler(t *testing.T) {
	client, seen := scripted(t,
		&provider.ChatResponse{ToolCalls: []provider.ToolCall{bashCall("1", "rm -rf /")}},
		&provider.ChatResponse{Content: "gave up"},
	)

	if _, err := RunHeadless(context.Background(), HeadlessConfig{
		Client:        client,
		Prompt:        "q",
		NeedsApproval: always,
	}); err != nil {
		t.Fatalf("RunHeadless: %v", err)
	}

	results := (*seen)[1].Messages[2].ToolResults
	if len(results) != 1 {
		t.Fatalf("got %d tool results, want 1", len(results))
	}
	if !results[0].IsError {
		t.Error("the result should be flagged as an error")
	}
	if !strings.Contains(results[0].Content, "approval") {
		t.Errorf("result %q does not explain that approval was unavailable", results[0].Content)
	}
}

// Same for the ask tool, which has no interactive picker in a headless run.
func TestRunHeadlessWithoutAskHandler(t *testing.T) {
	client, seen := scripted(t,
		&provider.ChatResponse{ToolCalls: []provider.ToolCall{{
			ID:    "1",
			Name:  tools.AskDef.Name,
			Input: map[string]any{"question": "which one?"},
		}}},
		&provider.ChatResponse{Content: "answered anyway"},
	)

	if _, err := RunHeadless(context.Background(), HeadlessConfig{Client: client, Prompt: "q"}); err != nil {
		t.Fatalf("RunHeadless: %v", err)
	}

	results := (*seen)[1].Messages[2].ToolResults
	if len(results) != 1 || !results[0].IsError {
		t.Fatalf("got %+v, want a single error result", results)
	}
	if !strings.Contains(results[0].Content, "ask tool") {
		t.Errorf("result %q does not name the unavailable tool", results[0].Content)
	}
}

// A configured approval handler gets the gated call, and whatever it returns is
// what the model sees.
func TestRunHeadlessUsesApprovalHandler(t *testing.T) {
	var gotCommand string
	client, seen := scripted(t,
		&provider.ChatResponse{ToolCalls: []provider.ToolCall{bashCall("1", "git push")}},
		&provider.ChatResponse{Content: "done"},
	)

	if _, err := RunHeadless(context.Background(), HeadlessConfig{
		Client:        client,
		Prompt:        "q",
		NeedsApproval: always,
		OnNeedsApproval: func(_ context.Context, step ToolStep) provider.ToolResult {
			gotCommand = step.Command
			return provider.ToolResult{ToolCallID: step.ToolCall.ID, Content: "approved and run"}
		},
	}); err != nil {
		t.Fatalf("RunHeadless: %v", err)
	}

	if gotCommand != "git push" {
		t.Errorf("handler saw command %q, want %q", gotCommand, "git push")
	}
	if got := (*seen)[1].Messages[2].ToolResults[0].Content; got != "approved and run" {
		t.Errorf("model saw result %q, want the handler's output", got)
	}
}

// The request carries through the settings the caller configured, not defaults
// invented inside the loop.
func TestRunHeadlessPassesRequestSettings(t *testing.T) {
	client, seen := scripted(t, &provider.ChatResponse{Content: "ok"})

	if _, err := RunHeadless(context.Background(), HeadlessConfig{
		Client: client,
		Model:  "claude-haiku-4-5-20251001",
		System: "be terse",
		Prompt: "q",
		Tools:  tools.HeadlessDefs,
		Effort: "low",
	}); err != nil {
		t.Fatalf("RunHeadless: %v", err)
	}

	req := (*seen)[0]
	if req.Model != "claude-haiku-4-5-20251001" {
		t.Errorf("model = %q, want it passed through", req.Model)
	}
	if req.System != "be terse" {
		t.Errorf("system = %q, want it passed through", req.System)
	}
	if req.Effort != "low" {
		t.Errorf("effort = %q, want it passed through", req.Effort)
	}
	if got, want := strings.Join(provider.ToolNames(req.Tools), ","), "read,bash,grep,glob,command"; got != want {
		t.Errorf("tools = %q, want %q", got, want)
	}
}

// ---------------------------------------------------------------------------
// Judge
// ---------------------------------------------------------------------------

func TestJudgeBashCommand(t *testing.T) {
	tests := []struct {
		name    string
		reply   string
		want    bool
		wantErr bool
	}{
		{name: "safe", reply: "safe", want: true},
		{name: "padded and capitalised", reply: "  SAFE\n", want: true},
		{name: "unsafe", reply: "unsafe", want: false},
		{name: "a sentence rather than a verdict", reply: "safe, but be careful", want: false},
		{name: "empty", reply: "", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := fakeAgentClient{
				chatFn: func(_ context.Context, req provider.ChatRequest) (*provider.ChatResponse, error) {
					// The judge is a bare classifier: no tools, and the command
					// must reach it in the prompt.
					if len(req.Tools) != 0 {
						t.Errorf("the judge was given %d tools, want none", len(req.Tools))
					}
					if !strings.Contains(req.Messages[0].Content, "git push") {
						t.Errorf("judge prompt %q does not carry the command", req.Messages[0].Content)
					}
					return &provider.ChatResponse{Content: tt.reply}, nil
				},
			}

			got, err := JudgeBashCommand(context.Background(), client, "m", "git push")
			if err != nil {
				t.Fatalf("JudgeBashCommand: %v", err)
			}
			if got != tt.want {
				t.Errorf("verdict for reply %q = %v, want %v", tt.reply, got, tt.want)
			}
		})
	}
}

// A judge that cannot be reached must not read as a "safe" verdict.
func TestJudgeBashCommandFailsClosedOnError(t *testing.T) {
	client := fakeAgentClient{
		chatFn: func(context.Context, provider.ChatRequest) (*provider.ChatResponse, error) {
			return nil, errors.New("network down")
		},
	}

	safe, err := JudgeBashCommand(context.Background(), client, "m", "rm -rf /")
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if safe {
		t.Error("a failed judge call must not report the command as safe")
	}
}
