package anthropic

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"charm.land/fantasy"
	fanthropic "charm.land/fantasy/providers/anthropic"

	"github.com/matteo-psnt/termwise/internal/catalog"
	"github.com/matteo-psnt/termwise/internal/provider"
)

const (
	defaultBaseURL = "https://api.anthropic.com"
	apiVersion     = "2023-06-01"

	// maxOutputPlain caps a reply with thinking off. A quick command and its
	// explanation fit easily; the cap only stops a runaway answer.
	maxOutputPlain = 8192
	// maxOutputThinking leaves room for thinking plus the visible reply when
	// the model reasons. Budget-style thinking adds its budget on top.
	maxOutputThinking = 16000
)

// thinkingBudgets maps an effort level to a token budget for models that take
// a budget instead of an effort level (Haiku 4.5). Anthropic's minimum is 1024.
var thinkingBudgets = map[string]int64{
	"low":    1024,
	"medium": 4096,
	"high":   8192,
}

// A thinking block is only valid after the exact system prompt, tools and
// messages that came before it, and newer models reject a request that replays
// one after a change. Ours do change: old tool output is dropped to fit the
// context window, and a resumed session gets today's system prompt. This asks
// the API to leave such blocks out instead of failing the request.
const thinkingBindingBeta = "thinking-binding-controls-2026-08-01"

var dropStaleThinking = map[string]any{"thinking.block_binding.prefix_mismatch_behavior": "drop_block"}

// newModel builds the fantasy language model for Anthropic.
func newModel(cfg provider.Config) (fantasy.LanguageModel, error) {
	opts := []fanthropic.Option{
		fanthropic.WithAPIKey(cfg.APIKey),
		fanthropic.WithHeaders(map[string]string{"anthropic-beta": thinkingBindingBeta}),
	}
	if cfg.BaseURL != "" {
		opts = append(opts, fanthropic.WithBaseURL(cfg.BaseURL))
	}
	p, err := fanthropic.New(opts...)
	if err != nil {
		return nil, err
	}
	return p.LanguageModel(context.Background(), cfg.Model)
}

// options turns a model and effort into Anthropic request settings. Models
// with effort levels get adaptive thinking at that effort; models that only
// toggle thinking get a token budget; an empty effort means no thinking.
func options(modelID, effort string) provider.CallOptions {
	if effort == "" {
		return provider.CallOptions{MaxOutputTokens: maxOutputPlain}
	}
	md, ok := catalog.Lookup("anthropic", modelID)
	if !ok || md.Thinking == catalog.ThinkingNever || md.Thinking == catalog.ThinkingNone {
		return provider.CallOptions{MaxOutputTokens: maxOutputPlain}
	}
	// Newer models send empty thinking text unless a display is asked for,
	// and fantasy's list of them does not cover every family (Haiku 5.5).
	// Asking is accepted by every thinking model, so always ask.
	display := fanthropic.ThinkingDisplaySummarized
	if md.SupportsEffort() {
		e := fanthropic.Effort(effort)
		return provider.CallOptions{
			MaxOutputTokens: maxOutputThinking,
			ProviderOptions: fantasy.ProviderOptions{
				fanthropic.Name: &fanthropic.ProviderOptions{Effort: &e, ThinkingDisplay: &display, ExtraBody: dropStaleThinking},
			},
		}
	}
	budget, ok := thinkingBudgets[effort]
	if !ok {
		budget = thinkingBudgets["medium"]
	}
	return provider.CallOptions{
		MaxOutputTokens: budget + maxOutputPlain,
		ProviderOptions: fantasy.ProviderOptions{
			fanthropic.Name: &fanthropic.ProviderOptions{
				Thinking:        &fanthropic.ThinkingProviderOption{BudgetTokens: budget},
				ThinkingDisplay: &display,
			},
		},
	}
}

// markCache returns msgs with a prompt-cache breakpoint on the last message.
//
// The breakpoint rides the end of the conversation rather than sitting on the
// system block, which is the placement the Anthropic docs lead with. It has
// to: the tool definitions and system prompt are smaller than Haiku 4.5's
// 4096-token minimum cacheable prefix, so a breakpoint there never caches.
// On the end of the conversation it covers tools, system prompt and every
// message before it, and each request in the agent loop reads the previous
// request's prefix from cache.
//
// The slice and the last message are copied, so the stored history never
// carries a marker: only one breakpoint is ever sent, well inside the
// four-per-request limit.
func markCache(msgs []fantasy.Message) []fantasy.Message {
	if len(msgs) == 0 {
		return msgs
	}
	out := make([]fantasy.Message, len(msgs))
	copy(out, msgs)
	last := out[len(out)-1]
	opts := make(fantasy.ProviderOptions, len(last.ProviderOptions)+1)
	for k, v := range last.ProviderOptions {
		opts[k] = v
	}
	opts[fanthropic.Name] = &fanthropic.ProviderCacheControlOptions{
		CacheControl: fanthropic.CacheControl{Type: "ephemeral"},
	}
	last.ProviderOptions = opts
	out[len(out)-1] = last
	return out
}

// listModels asks the Anthropic API which models the key can use.
func listModels(ctx context.Context, cfg provider.Config) ([]provider.Model, error) {
	base := cfg.BaseURL
	if base == "" {
		base = defaultBaseURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/v1/models?limit=1000", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("x-api-key", cfg.APIKey)
	req.Header.Set("anthropic-version", apiVersion)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, provider.MapError(err)
	}
	defer resp.Body.Close() //nolint:errcheck // Read-only body.
	if resp.StatusCode != http.StatusOK {
		return nil, provider.StatusError(resp)
	}

	var body struct {
		Data []struct {
			ID          string `json:"id"`
			DisplayName string `json:"display_name"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("anthropic: decode models: %w", err)
	}
	out := make([]provider.Model, 0, len(body.Data))
	for _, m := range body.Data {
		out = append(out, provider.Model{ID: m.ID, DisplayName: m.DisplayName})
	}
	return out, nil
}
