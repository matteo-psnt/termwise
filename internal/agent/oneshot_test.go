package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"

	"github.com/matteo-psnt/termwise/internal/provider"
	_ "github.com/matteo-psnt/termwise/internal/provider/builtin"
)

// TestMain points HOME at an empty directory: the catalog loads once per
// process and would otherwise read the user's cached copy.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "termwise-agent-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("HOME", home) //nolint:errcheck,gosec // Cannot fail for a valid name.
	code := m.Run()
	os.RemoveAll(home) //nolint:errcheck,gosec // Best-effort cleanup.
	os.Exit(code)
}

// anthropicReply is a scripted Messages API reply.
type anthropicReply struct {
	thinking, text string
	stopReason     string
}

// serve starts a server that streams r, and returns its URL and a func that
// decodes the last request body.
func (r anthropicReply) serve(t *testing.T) (baseURL string, body func() map[string]any) {
	t.Helper()
	var raw []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		raw, _ = io.ReadAll(req.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		ev := func(typ, data string) {
			fmt.Fprintf(w, "event: %s\ndata: {\"type\":%q%s}\n\n", typ, typ, data) //nolint:errcheck,gosec // Test server.
		}
		ev("message_start", `,"message":{"id":"m","type":"message","role":"assistant","model":"m","content":[],"usage":{"input_tokens":1,"output_tokens":1}}`)
		if r.thinking != "" {
			ev("content_block_start", `,"index":0,"content_block":{"type":"thinking","thinking":"","signature":""}`)
			ev("content_block_delta", fmt.Sprintf(`,"index":0,"delta":{"type":"thinking_delta","thinking":%q}`, r.thinking))
			ev("content_block_stop", `,"index":0`)
		}
		if r.text != "" {
			ev("content_block_start", `,"index":1,"content_block":{"type":"text","text":""}`)
			ev("content_block_delta", fmt.Sprintf(`,"index":1,"delta":{"type":"text_delta","text":%q}`, r.text))
			ev("content_block_stop", `,"index":1`)
		}
		ev("message_delta", fmt.Sprintf(`,"delta":{"stop_reason":%q},"usage":{"output_tokens":1}`, r.stopReason))
		ev("message_stop", "")
	}))
	t.Cleanup(srv.Close)
	return srv.URL, func() map[string]any {
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("request body %q: %v", raw, err)
		}
		return m
	}
}

func judge(t *testing.T, baseURL, modelID string) (bool, error) {
	t.Helper()
	model, err := provider.NewModel("anthropic", provider.Config{APIKey: "sk-test", Model: modelID, BaseURL: baseURL})
	if err != nil {
		t.Fatal(err)
	}
	return Judge(context.Background(), model, "ls")
}

// Thinking counts toward max_tokens, so the judge has to leave room for it
// and ask for little of it, without switching it on where it is off.
func TestJudgeRequestLeavesRoomForThinking(t *testing.T) {
	for modelID, wantEffort := range map[string]any{
		"claude-haiku-5-5":          "low",
		"claude-opus-4-8":           "low",
		"claude-haiku-4-5-20251001": nil, // thinks only when asked
		"not-in-the-catalog":        nil,
	} {
		t.Run(modelID, func(t *testing.T) {
			url, body := anthropicReply{thinking: "ls only reads", text: "safe", stopReason: "end_turn"}.serve(t)
			safe, err := judge(t, url, modelID)
			if err != nil || !safe {
				t.Fatalf("Judge = %v, %v, want safe", safe, err)
			}
			req := body()
			if got := req["max_tokens"]; got != float64(completeMaxTokens) {
				t.Errorf("max_tokens = %v, want %d", got, completeMaxTokens)
			}
			output, _ := req["output_config"].(map[string]any)
			if got := output["effort"]; got != wantEffort {
				t.Errorf("effort = %v, want %v", got, wantEffort)
			}
			thinking, _ := req["thinking"].(map[string]any)
			if wantEffort == nil && thinking != nil {
				t.Errorf("thinking = %v, want none sent", thinking)
			}
			if thinking["type"] == "disabled" {
				t.Error("thinking disabled, which some models reject")
			}
		})
	}
}

// A reply cut off at the cap never approves a command, even when the part
// that arrived reads "safe".
func TestJudgeTruncatedReplyIsUnsafe(t *testing.T) {
	for name, reply := range map[string]anthropicReply{
		"thinking only": {thinking: "hmm", stopReason: "max_tokens"},
		"text cut off":  {text: "safe", stopReason: "max_tokens"},
	} {
		t.Run(name, func(t *testing.T) {
			url, _ := reply.serve(t)
			safe, err := judge(t, url, "claude-haiku-5-5")
			if safe || !errors.Is(err, errTruncated) {
				t.Errorf("Judge = %v, %v, want unsafe and errTruncated", safe, err)
			}
		})
	}
}

// Models are looked up by the provider name they report, which has to lead to
// the options of the provider they came from.
func TestLowEffortMatchesTheModelsProvider(t *testing.T) {
	for _, tt := range []struct{ provider, model, effort string }{
		{"openai", "gpt-5.4-mini", "low"},
		{"openai", "gpt-5.4-pro", "medium"}, // has no lower level
		{"openai", "gpt-4.1-mini", ""},
		{"chatgpt", "gpt-5.4-mini", "low"},
		{"groq", "openai/gpt-oss-20b", "low"},
		{"deepseek", "deepseek-flash", "low"},
		{"ollama", "qwen3", ""},
	} {
		model, err := provider.NewModel(tt.provider, provider.Config{APIKey: "k", Model: tt.model})
		if err != nil {
			t.Fatal(err)
		}
		want := provider.Options(tt.provider, tt.model, tt.effort).ProviderOptions
		if got := lowEffort(model); (tt.effort != "") != (got != nil) || !reflect.DeepEqual(got, want) {
			t.Errorf("%s/%s: options = %v, want %v", tt.provider, tt.model, got, want)
		}
	}
}
