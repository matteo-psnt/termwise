package chatgpt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"charm.land/fantasy"

	"github.com/matteo-psnt/termwise/internal/provider"
)

func stubToken(t *testing.T) {
	t.Helper()
	old := token
	token = func(context.Context) (string, error) { return "plan-token", nil }
	t.Cleanup(func() { token = old })
}

func TestPlanBodyFollowsThePlanRules(t *testing.T) {
	in := `{"model":"gpt-5.4","stream":true,"store":true,"max_output_tokens":8192,"temperature":0.2,
		"input":[{"role":"system","content":"be brief"},{"role":"user","content":"hi"}],
		"tools":[{"type":"function","name":"bash"},{"type":"function","name":"read"},{"type":"web_search"}]}`
	out, err := planBody([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(out, &body); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"max_output_tokens", "temperature"} {
		if _, ok := body[k]; ok {
			t.Errorf("%s was sent", k)
		}
	}
	if body["store"] != false {
		t.Errorf("store = %v", body["store"])
	}
	if role := body["input"].([]any)[0].(map[string]any)["role"]; role != "developer" {
		t.Errorf("system item role = %v", role)
	}
	tools := body["tools"].([]any)
	if len(tools) != 2 || tools[0].(map[string]any)["type"] != "web_search" {
		t.Fatalf("tools = %v", tools)
	}
	ns := tools[1].(map[string]any)
	if ns["type"] != "namespace" || ns["name"] != namespace || len(ns["tools"].([]any)) != 2 {
		t.Errorf("namespace = %v", ns)
	}
}

func TestPlanBodyRefusesNonStreamingRequests(t *testing.T) {
	if _, err := planBody([]byte(`{"model":"m","stream":false}`)); !errors.Is(err, errNotStreaming) {
		t.Errorf("err = %v", err)
	}
}

// sse writes a minimal Responses API stream that says text.
func sse(w http.ResponseWriter, text string) {
	w.Header().Set("Content-Type", "text/event-stream")
	ev := func(typ string, data map[string]any) {
		data["type"] = typ
		b, _ := json.Marshal(data)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", typ, b) //nolint:errcheck,gosec // Test server.
	}
	resp := map[string]any{"id": "resp_1", "object": "response", "status": "in_progress", "model": "gpt-5.4", "output": []any{}}
	ev("response.created", map[string]any{"response": resp, "sequence_number": 0})
	item := map[string]any{"id": "msg_1", "type": "message", "role": "assistant", "status": "in_progress", "content": []any{}}
	ev("response.output_item.added", map[string]any{"output_index": 0, "item": item, "sequence_number": 1})
	ev("response.output_text.delta", map[string]any{"item_id": "msg_1", "output_index": 0, "content_index": 0, "delta": text, "sequence_number": 2})
	done := map[string]any{"id": "msg_1", "type": "message", "role": "assistant", "status": "completed",
		"content": []any{map[string]any{"type": "output_text", "text": text, "annotations": []any{}}}}
	ev("response.output_item.done", map[string]any{"output_index": 0, "item": done, "sequence_number": 3})
	resp["status"] = "completed"
	resp["output"] = []any{done}
	resp["usage"] = map[string]any{"input_tokens": 10, "output_tokens": 2, "total_tokens": 12,
		"input_tokens_details": map[string]any{"cached_tokens": 0}, "output_tokens_details": map[string]any{"reasoning_tokens": 0}}
	ev("response.completed", map[string]any{"response": resp, "sequence_number": 4})
}

type fakeAPI struct {
	mu     sync.Mutex
	auth   string
	body   map[string]any
	status int
	errMsg string
}

func (f *fakeAPI) server(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.auth = r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &f.body)
		switch {
		case r.URL.Path == "/models":
			w.Write([]byte(`{"models":[{"slug":"gpt-5.4","display_name":"GPT-5.4","visibility":"list"},{"slug":"hidden","display_name":"H","visibility":"hide"}]}`)) //nolint:errcheck,gosec // Test server.
		case f.status != 0:
			w.WriteHeader(f.status)
			w.Write([]byte(f.errMsg)) //nolint:errcheck,gosec // Test server.
		default:
			sse(w, "hello")
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestStreamGoesThroughThePlanRoute(t *testing.T) {
	stubToken(t)
	f := &fakeAPI{}
	srv := f.server(t)
	m, err := newModel(provider.Config{Model: "gpt-5.4", BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	maxTokens := int64(100)
	stream, err := m.Stream(context.Background(), fantasy.Call{
		Prompt:          fantasy.Prompt{fantasy.NewUserMessage("hi")},
		MaxOutputTokens: &maxTokens,
		Tools:           []fantasy.Tool{fantasy.FunctionTool{Name: "bash", Description: "run", InputSchema: map[string]any{"type": "object"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	for part := range stream {
		if part.Type == fantasy.StreamPartTypeError {
			t.Fatal(part.Error)
		}
		if part.Type == fantasy.StreamPartTypeTextDelta {
			text.WriteString(part.Delta)
		}
	}
	if text.String() != "hello" {
		t.Errorf("text = %q", text.String())
	}
	if f.auth != "Bearer plan-token" {
		t.Errorf("Authorization = %q", f.auth)
	}
	if _, ok := f.body["max_output_tokens"]; ok {
		t.Error("max_output_tokens reached the plan route")
	}
	if tools := f.body["tools"].([]any); tools[0].(map[string]any)["type"] != "namespace" {
		t.Errorf("tools = %v", tools)
	}
}

func TestUsageLimitSurfacesAsAPlanError(t *testing.T) {
	stubToken(t)
	f := &fakeAPI{status: http.StatusTooManyRequests, errMsg: `{"error":{"code":"subscription_sharing_usage_limit_exceeded","message":"limit"}}`}
	srv := f.server(t)
	m, err := newModel(provider.Config{Model: "gpt-5.4", BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	stream, err := m.Stream(context.Background(), fantasy.Call{Prompt: fantasy.Prompt{fantasy.NewUserMessage("hi")}})
	if err == nil {
		for part := range stream {
			if part.Type == fantasy.StreamPartTypeError {
				err = part.Error
			}
		}
	}
	var pe *PlanError
	if !errors.As(err, &pe) || pe.Code != "subscription_sharing_usage_limit_exceeded" {
		t.Fatalf("err = %v (%T)", err, err)
	}
	var mapped *provider.Error
	if !errors.As(provider.MapError(err), &mapped) || mapped.Kind != provider.ErrRateLimit ||
		!strings.Contains(mapped.Reason, "chatgpt.com/settings/usage") {
		t.Errorf("mapped = %+v", mapped)
	}
}

func TestListModelsKeepsListedOnes(t *testing.T) {
	stubToken(t)
	f := &fakeAPI{}
	srv := f.server(t)
	ms, err := listModels(context.Background(), provider.Config{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) != 1 || ms[0].ID != "gpt-5.4" || ms[0].DisplayName != "GPT-5.4" {
		t.Errorf("models = %+v", ms)
	}
}

func TestOptionsNeverRetryOrCap(t *testing.T) {
	co := options("gpt-5.4-nano", "low")
	if co.MaxRetries == nil || *co.MaxRetries != 0 || co.MaxOutputTokens != 0 {
		t.Errorf("options = %+v", co)
	}
	if len(co.ProviderOptions) == 0 {
		t.Error("no reasoning options; catalog lookup through openai failed")
	}
}
