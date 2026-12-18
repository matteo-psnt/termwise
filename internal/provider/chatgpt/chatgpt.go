// Package chatgpt is the provider for requests paid by the user's ChatGPT
// plan through Sign in with ChatGPT. It speaks the ordinary OpenAI Responses
// API with the plan's access token, under the rules OpenAI sets for it:
// https://developers.openai.com/siwc/token-sharing-open-source/preview-limitations
package chatgpt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"charm.land/fantasy"
	fopenai "charm.land/fantasy/providers/openai"

	"github.com/matteo-psnt/termwise/internal/auth"
	"github.com/matteo-psnt/termwise/internal/catalog"
	"github.com/matteo-psnt/termwise/internal/provider"
)

// Name is the provider's config name.
const Name = "chatgpt"

const (
	baseURL = "https://api.openai.com/v1"
	// namespace groups termwise's function tools, as the plan route asks.
	namespace = "termwise"
)

// token returns the plan's access token; tests replace it.
var token = func(ctx context.Context) (string, error) {
	dir, err := auth.ConfigDir()
	if err != nil {
		return "", err
	}
	return auth.ChatGPT{Dir: dir}.Token(ctx)
}

// Register adds the ChatGPT plan provider to the registry.
func Register() {
	provider.Register(provider.Info{
		Name:        Name,
		DisplayName: "ChatGPT plan",
		LoginOnly:   true,
		NewModel:    newModel,
		ListModels:  listModels,
		Options:     options,
	})
}

func newModel(cfg provider.Config) (fantasy.LanguageModel, error) {
	p, err := fopenai.New(
		// The transport sets the real Authorization header per request; the
		// SDK insists on having a key.
		fopenai.WithAPIKey("chatgpt-plan"),
		fopenai.WithBaseURL(base(cfg)),
		fopenai.WithUseResponsesAPI(),
		fopenai.WithHTTPClient(&http.Client{Transport: planTransport{base: http.DefaultTransport}}),
	)
	if err != nil {
		return nil, err
	}
	return p.LanguageModel(context.Background(), cfg.Model)
}

func base(cfg provider.Config) string {
	if cfg.BaseURL != "" {
		return strings.TrimRight(cfg.BaseURL, "/")
	}
	return baseURL
}

// options asks for reasoning at the given effort with summaries, like the
// openai provider, but never sets an output cap: the plan route rejects
// max_output_tokens. Requests are not retried (OpenAI: don't loop on plan
// errors; a usage-limit 429 must not be retried at all).
func options(modelID, effort string) provider.CallOptions {
	noRetry := 0
	co := provider.CallOptions{MaxRetries: &noRetry}
	md, ok := catalog.Lookup(Name, modelID)
	if effort == "" || !ok || !md.SupportsEffort() {
		return co
	}
	e := fopenai.ReasoningEffort(effort)
	summary := "auto"
	co.ProviderOptions = fantasy.ProviderOptions{
		fopenai.Name: &fopenai.ResponsesProviderOptions{ReasoningEffort: &e, ReasoningSummary: &summary},
	}
	return co
}

// listModels returns the models the signed-in account may use. The plan
// route answers /models with its own shape: {"models":[{slug, display_name,
// visibility}]}, and only "list" entries are meant to be offered.
func listModels(ctx context.Context, cfg provider.Config) ([]provider.Model, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base(cfg)+"/models", nil)
	if err != nil {
		return nil, err
	}
	resp, err := (&http.Client{Transport: planTransport{base: http.DefaultTransport}}).Do(req)
	if err != nil {
		return nil, provider.MapError(err)
	}
	defer resp.Body.Close() //nolint:errcheck // Read-only body.
	if resp.StatusCode != http.StatusOK {
		return nil, provider.StatusError(resp)
	}
	var body struct {
		Models []struct {
			Slug        string `json:"slug"`
			DisplayName string `json:"display_name"`
			Visibility  string `json:"visibility"`
		} `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&body); err != nil {
		return nil, fmt.Errorf("reading the ChatGPT model list: %w", err)
	}
	var out []provider.Model
	for _, m := range body.Models {
		if m.Visibility == "list" && m.Slug != "" {
			out = append(out, provider.Model{ID: m.Slug, DisplayName: m.DisplayName})
		}
	}
	return out, nil
}

// planTransport authorises each request with the plan's token and reshapes
// Responses API bodies to what the plan route accepts.
type planTransport struct {
	base http.RoundTripper
}

func (t planTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	tok, err := token(req.Context())
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		return nil, provider.NewError(provider.ErrAuth, err.Error(), err)
	}
	r := req.Clone(req.Context())
	r.Header.Set("Authorization", "Bearer "+tok)
	r.Header.Del("OpenAI-Organization")
	r.Header.Del("OpenAI-Project")

	isResponses := req.Method == http.MethodPost && strings.HasSuffix(req.URL.Path, "/responses")
	if isResponses && req.Body != nil {
		raw, err := io.ReadAll(req.Body)
		req.Body.Close() //nolint:errcheck,gosec // Fully read.
		if err != nil {
			return nil, err
		}
		body, err := planBody(raw)
		if err != nil {
			return nil, err
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		r.ContentLength = int64(len(body))
		r.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }
	}

	resp, err := t.base.RoundTrip(r)
	if err != nil || resp.StatusCode < 400 {
		return resp, err
	}
	return nil, planError(resp)
}

// unsupported are request fields the plan route rejects.
var unsupported = []string{
	"background", "conversation", "max_output_tokens", "max_tool_calls",
	"metadata", "moderation", "multi_agent", "prompt", "prompt_cache_retention",
	"safety_identifier", "temperature", "top_logprobs", "top_p", "truncation",
	"user", "previous_response_id", "service_tier",
}

// errNotStreaming catches a caller that forgot the plan route only streams.
var errNotStreaming = errors.New("ChatGPT plan requests must stream")

// planBody rewrites a Responses API request body for the plan route.
func planBody(raw []byte) ([]byte, error) {
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, fmt.Errorf("reading the request body: %w", err)
	}
	if stream, _ := body["stream"].(bool); !stream {
		return nil, errNotStreaming
	}
	for _, k := range unsupported {
		delete(body, k)
	}
	body["store"] = false

	if input, ok := body["input"].([]any); ok {
		for _, item := range input {
			if m, ok := item.(map[string]any); ok && m["role"] == "system" {
				m["role"] = "developer"
			}
		}
	}

	if tools, ok := body["tools"].([]any); ok && len(tools) > 0 {
		var fns, rest []any
		for _, tool := range tools {
			m, _ := tool.(map[string]any)
			if m != nil && (m["type"] == "function" || m["type"] == "custom") {
				fns = append(fns, tool)
			} else {
				rest = append(rest, tool)
			}
		}
		if len(fns) > 0 {
			rest = append(rest, map[string]any{
				"type":        "namespace",
				"name":        namespace,
				"description": "termwise's tools for inspecting the user's machine",
				"tools":       fns,
			})
		}
		body["tools"] = rest
	}
	return json.Marshal(body)
}

// PlanError is a failed request on the plan route, with OpenAI's code.
type PlanError struct {
	Status int
	Code   string
	Detail string
}

func (e *PlanError) Error() string {
	switch e.Code {
	case "subscription_sharing_usage_limit_exceeded":
		return "ChatGPT plan usage limit reached; see https://chatgpt.com/settings/usage"
	case "subscription_sharing_user_not_eligible":
		return "this ChatGPT account cannot use its plan in other apps"
	case "subscription_sharing_usage_unavailable":
		return "ChatGPT plan usage is unavailable right now; try again shortly"
	case "subscription_sharing_invalid_user":
		return "your ChatGPT session is no longer valid; run `tw login chatgpt`"
	}
	msg := fmt.Sprintf("ChatGPT plan request failed: HTTP %d", e.Status)
	if e.Code != "" {
		msg += " (" + e.Code + ")"
	}
	if e.Detail != "" {
		msg += ": " + e.Detail
	}
	return msg
}

func planError(resp *http.Response) error {
	defer resp.Body.Close() //nolint:errcheck // Read-only body.
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	pe := &PlanError{Status: resp.StatusCode}
	var body struct {
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Param   string `json:"param"`
		} `json:"error"`
		Detail string `json:"detail"`
	}
	if json.Unmarshal(raw, &body) == nil {
		if body.Error != nil {
			pe.Code, pe.Detail = body.Error.Code, body.Error.Message
			if body.Error.Param != "" {
				pe.Detail += " (param " + body.Error.Param + ")"
			}
		} else {
			pe.Detail = body.Detail
		}
	} else {
		pe.Detail = strings.TrimSpace(string(raw))
	}
	return provider.NewError(pe.kind(), pe.Error(), pe)
}

func (e *PlanError) kind() provider.ErrorKind {
	switch {
	case e.Code == "subscription_sharing_usage_limit_exceeded":
		return provider.ErrRateLimit
	case e.Status == http.StatusUnauthorized || e.Code == "subscription_sharing_user_not_eligible" ||
		e.Code == "subscription_sharing_invalid_user":
		return provider.ErrAuth
	case e.Status == http.StatusNotFound:
		return provider.ErrModelNotFound
	}
	return provider.ErrProvider
}
