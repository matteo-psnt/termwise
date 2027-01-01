package anthropic

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"charm.land/fantasy"
	fanthropic "charm.land/fantasy/providers/anthropic"

	"github.com/matteo-psnt/termwise/internal/provider"
)

func anthropicOpts(t *testing.T, co provider.CallOptions) *fanthropic.ProviderOptions {
	t.Helper()
	v, ok := co.ProviderOptions[fanthropic.Name]
	if !ok {
		return nil
	}
	po, ok := v.(*fanthropic.ProviderOptions)
	if !ok {
		t.Fatalf("anthropic options have type %T", v)
	}
	return po
}

func TestOptionsNoEffortMeansNoThinking(t *testing.T) {
	co := options("claude-sonnet-4-6", "")
	if anthropicOpts(t, co) != nil {
		t.Error("thinking options sent with no effort")
	}
	if co.MaxOutputTokens != maxOutputPlain {
		t.Errorf("max tokens = %d, want %d", co.MaxOutputTokens, maxOutputPlain)
	}
}

func TestOptionsEffortModel(t *testing.T) {
	co := options("claude-sonnet-4-6", "high")
	po := anthropicOpts(t, co)
	if po == nil || po.Effort == nil || *po.Effort != "high" {
		t.Fatalf("want adaptive thinking at high effort, got %+v", po)
	}
	if po.Thinking != nil {
		t.Error("effort models must not also get a budget")
	}
}

// Haiku 4.5 reasons on a token budget, so effort maps to a budget that has to
// fit under max_tokens with room left for the reply.
func TestOptionsBudgetModel(t *testing.T) {
	co := options("claude-haiku-4-5-20251001", "medium")
	po := anthropicOpts(t, co)
	if po == nil || po.Thinking == nil {
		t.Fatalf("want budget thinking, got %+v", po)
	}
	if po.Effort != nil {
		t.Error("budget models must not get an effort level")
	}
	if got := po.Thinking.BudgetTokens; got != thinkingBudgets["medium"] {
		t.Errorf("budget = %d, want %d", got, thinkingBudgets["medium"])
	}
	if co.MaxOutputTokens <= po.Thinking.BudgetTokens {
		t.Errorf("max tokens %d must exceed the budget %d", co.MaxOutputTokens, po.Thinking.BudgetTokens)
	}
}

func TestOptionsUnknownModelNoThinking(t *testing.T) {
	if anthropicOpts(t, options("not-a-model", "high")) != nil {
		t.Error("unknown model should not get thinking options")
	}
}

func TestMarkCacheCopiesAndMarksOnlyTheLastMessage(t *testing.T) {
	msgs := []fantasy.Message{
		fantasy.NewUserMessage("first"),
		fantasy.NewUserMessage("second"),
	}
	out := markCache(msgs)
	if len(out) != 2 {
		t.Fatalf("len = %d", len(out))
	}
	if fanthropic.GetCacheControl(out[1].ProviderOptions) == nil {
		t.Error("last message not marked")
	}
	if fanthropic.GetCacheControl(out[0].ProviderOptions) != nil {
		t.Error("earlier message marked")
	}
	for i, m := range msgs {
		if fanthropic.GetCacheControl(m.ProviderOptions) != nil {
			t.Errorf("input message %d was modified", i)
		}
	}
}

func TestListModels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "sk-test" || r.Header.Get("anthropic-version") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Write([]byte(`{"data":[{"id":"claude-x","display_name":"Claude X"}]}`)) //nolint:errcheck,gosec // Test server.
	}))
	defer srv.Close()

	ms, err := listModels(context.Background(), provider.Config{APIKey: "sk-test", BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) != 1 || ms[0].ID != "claude-x" || ms[0].DisplayName != "Claude X" {
		t.Errorf("models = %+v", ms)
	}

	_, err = listModels(context.Background(), provider.Config{APIKey: "wrong", BaseURL: srv.URL})
	var pe *provider.Error
	if !asProviderError(err, &pe) || pe.Kind != provider.ErrAuth {
		t.Errorf("bad key: want ErrAuth, got %v", err)
	}
}

func asProviderError(err error, target **provider.Error) bool {
	pe, ok := err.(*provider.Error) //nolint:errorlint // StatusError returns the concrete type.
	if ok {
		*target = pe
	}
	return ok
}

// The setting needs the beta header, and only adaptive thinking takes it.
func TestRequestsDropStaleThinking(t *testing.T) {
	for modelID, want := range map[string]any{
		"claude-haiku-5-5":          "drop_block",
		"claude-haiku-4-5-20251001": nil,
	} {
		t.Run(modelID, func(t *testing.T) {
			var beta string
			var body struct {
				Thinking struct {
					Type         string         `json:"type"`
					BlockBinding map[string]any `json:"block_binding"`
				} `json:"thinking"`
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				beta = r.Header.Get("anthropic-beta")
				_ = json.NewDecoder(r.Body).Decode(&body)
				w.WriteHeader(http.StatusBadRequest)
			}))
			defer srv.Close()

			m, err := newModel(provider.Config{APIKey: "sk-test", Model: modelID, BaseURL: srv.URL})
			if err != nil {
				t.Fatal(err)
			}
			co := options(modelID, "low")
			_, _ = m.Generate(context.Background(), fantasy.Call{
				Prompt:          fantasy.Prompt{fantasy.NewUserMessage("hi")},
				MaxOutputTokens: &co.MaxOutputTokens,
				ProviderOptions: co.ProviderOptions,
			})
			if beta != thinkingBindingBeta {
				t.Errorf("anthropic-beta = %q", beta)
			}
			if body.Thinking.Type == "" {
				t.Error("no thinking sent")
			}
			if got := body.Thinking.BlockBinding["prefix_mismatch_behavior"]; got != want {
				t.Errorf("prefix_mismatch_behavior = %v, want %v", got, want)
			}
		})
	}
}
