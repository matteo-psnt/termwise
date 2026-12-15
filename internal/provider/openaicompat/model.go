package openaicompat

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"charm.land/fantasy"
	fopenai "charm.land/fantasy/providers/openai"
	fcompat "charm.land/fantasy/providers/openaicompat"

	"github.com/matteo-psnt/termwise/internal/catalog"
	"github.com/matteo-psnt/termwise/internal/provider"
)

const (
	maxOutputPlain    = 8192
	maxOutputThinking = 16000
)

// newModel builds the fantasy language model for an OpenAI-compatible
// provider. OpenAI itself goes through fantasy's openai provider on the
// Responses API — the API reasoning summaries and Sign in with ChatGPT need —
// and everything else through openaicompat on Chat Completions.
func newModel(name, defaultURL string, cfg provider.Config) (fantasy.LanguageModel, error) {
	baseURL := cfg.BaseURL
	if baseURL == "" {
		baseURL = defaultURL
	}
	var (
		p   fantasy.Provider
		err error
	)
	if name == "openai" {
		p, err = fopenai.New(
			fopenai.WithAPIKey(cfg.APIKey),
			fopenai.WithBaseURL(baseURL),
			fopenai.WithUseResponsesAPI(),
		)
	} else {
		opts := []fcompat.Option{fcompat.WithName(name), fcompat.WithBaseURL(baseURL)}
		if cfg.APIKey != "" {
			opts = append(opts, fcompat.WithAPIKey(cfg.APIKey))
		}
		p, err = fcompat.New(opts...)
	}
	if err != nil {
		return nil, err
	}
	return p.LanguageModel(context.Background(), cfg.Model)
}

// options returns the request settings for a model at an effort level.
// Reasoning effort is only sent to models the catalog says accept it.
func options(name string) func(modelID, effort string) provider.CallOptions {
	return func(modelID, effort string) provider.CallOptions {
		return capOutput(name, modelID, requestOptions(name, modelID, effort))
	}
}

// capOutput keeps the output cap within what the catalog says the model
// allows, and sends no cap for models the catalog does not know (local
// Ollama models, new releases): a cap above a small model's limit is a 400.
func capOutput(name, modelID string, o provider.CallOptions) provider.CallOptions {
	md, ok := catalog.Lookup(name, modelID)
	if !ok || md.MaxOutput <= 0 {
		o.MaxOutputTokens = 0
	} else if o.MaxOutputTokens > int64(md.MaxOutput) {
		o.MaxOutputTokens = int64(md.MaxOutput)
	}
	return o
}

func requestOptions(name, modelID, effort string) provider.CallOptions {
	if effort == "" {
		return provider.CallOptions{MaxOutputTokens: maxOutputPlain}
	}
	md, ok := catalog.Lookup(name, modelID)
	if !ok || !md.SupportsEffort() {
		return provider.CallOptions{MaxOutputTokens: maxOutputPlain}
	}
	e := fopenai.ReasoningEffort(effort)
	if name == "openai" {
		summary := "auto"
		return provider.CallOptions{
			MaxOutputTokens: maxOutputThinking,
			ProviderOptions: fantasy.ProviderOptions{
				// Reasoning is not carried between steps: fantasy does not
				// replay reasoning items on the Responses API with
				// store=false, so asking for them encrypted buys nothing.
				fopenai.Name: &fopenai.ResponsesProviderOptions{
					ReasoningEffort:  &e,
					ReasoningSummary: &summary,
				},
			},
		}
	}
	return provider.CallOptions{
		MaxOutputTokens: maxOutputThinking,
		ProviderOptions: fantasy.ProviderOptions{
			name: &fcompat.ProviderOptions{ReasoningEffort: &e},
		},
	}
}

// listModels asks an OpenAI-compatible endpoint which models it serves.
func listModels(name, defaultURL string) func(context.Context, provider.Config) ([]provider.Model, error) {
	return func(ctx context.Context, cfg provider.Config) ([]provider.Model, error) {
		base := cfg.BaseURL
		if base == "" {
			base = defaultURL
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/models", nil)
		if err != nil {
			return nil, err
		}
		if cfg.APIKey != "" {
			req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
		}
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
				ID string `json:"id"`
			} `json:"data"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			return nil, fmt.Errorf("%s: decode models: %w", name, err)
		}
		out := make([]provider.Model, 0, len(body.Data))
		for _, m := range body.Data {
			out = append(out, provider.Model{ID: m.ID, DisplayName: m.ID})
		}
		return filterModels(name, out), nil
	}
}
