// Package catalog is termwise's source of model metadata: context windows,
// thinking support, effort levels and pricing.
//
// The data comes from catwalk, Charm's maintained model catalog, so nothing
// here is edited by hand. Lookups read an in-memory copy built from, in order
// of preference, the on-disk cache that Refresh writes and the snapshot
// embedded in the catwalk module. Which model IDs a provider will actually
// serve is a separate question, answered live by the provider (see
// config.ListProviderModels); the catalog only describes them.
package catalog

import (
	"sync"

	"charm.land/catwalk/v3/pkg/catwalk"
	"charm.land/catwalk/v3/pkg/embedded"
)

// Thinking says whether a model reasons, mirroring catwalk's modes.
type Thinking string

const (
	ThinkingNone       Thinking = ""           // no reasoning support recorded
	ThinkingAlways     Thinking = "always"     // reasons on every request
	ThinkingNever      Thinking = "never"      // cannot reason
	ThinkingToggleable Thinking = "toggleable" // reasoning can be switched on
)

// Model is the metadata termwise needs about one model.
type Model struct {
	ID            string
	Name          string
	ContextWindow int // tokens
	MaxOutput     int // default max output tokens
	Thinking      Thinking
	// EffortLevels are the reasoning effort values the model accepts, e.g.
	// low/medium/high. Empty for models that reason without an effort knob
	// (Haiku 4.5 takes a token budget instead) or do not reason at all.
	EffortLevels  []string
	DefaultEffort string
	Pricing       Pricing
}

// Pricing is in US dollars per million tokens.
type Pricing struct {
	Input, Output, CacheRead, CacheWrite float64
}

// SupportsEffort reports whether the model takes a reasoning effort level.
// A model can reason without one: Haiku 4.5 takes a token budget.
func (m Model) SupportsEffort() bool { return len(m.EffortLevels) > 0 }

// CanThink reports whether the model reasons, by effort level or by budget.
func (m Model) CanThink() bool {
	return m.Thinking == ThinkingAlways || m.Thinking == ThinkingToggleable || m.SupportsEffort()
}

// provider is one provider's models, in catwalk's display order.
type provider struct {
	defaultModel string
	models       []Model
	byID         map[string]int
}

var (
	mu       sync.RWMutex
	loadOnce sync.Once
	current  map[string]provider
)

func data() map[string]provider {
	loadOnce.Do(func() {
		providers, ok := readCache()
		if !ok {
			providers = embedded.GetAll()
		}
		mu.Lock()
		current = index(providers)
		mu.Unlock()
	})
	mu.RLock()
	defer mu.RUnlock()
	return current
}

// replace swaps in freshly fetched data for the rest of the process.
func replace(providers []catwalk.Provider) {
	data() // make sure the initial load cannot overwrite what we set below
	mu.Lock()
	current = index(providers)
	mu.Unlock()
}

// Lookup returns the metadata for a model, or false when the catalog does not
// know the provider or the model.
func Lookup(providerName, modelID string) (Model, bool) {
	if same, ok := sameModels[providerName]; ok {
		providerName = same
	}
	p, ok := data()[providerName]
	if !ok {
		return Model{}, false
	}
	i, ok := p.byID[modelID]
	if !ok {
		return Model{}, false
	}
	return p.models[i], true
}

// Models returns every model the catalog lists for a provider.
func Models(providerName string) []Model {
	return data()[providerName].models
}

// DefaultModel returns the provider's default model ID, or "" if unknown.
// termwise is a quick helper, so this is catwalk's default small model.
func DefaultModel(providerName string) string {
	p := data()[providerName]
	if id, ok := defaultOverrides[providerName]; ok {
		if _, known := p.byID[id]; known {
			return id
		}
	}
	return p.defaultModel
}

// sameModels maps providers that serve another catalog provider's models
// under the same IDs, for metadata. The ChatGPT plan serves OpenAI's models.
var sameModels = map[string]string{
	"chatgpt": "openai",
}

// defaultOverrides replaces catwalk's default small model where termwise has
// measured a better one. Haiku 5.5 at medium effort beat Haiku 4.5 on real
// prompts at about a tenth of the cost (docs/research, 2026-12-14).
var defaultOverrides = map[string]string{
	"anthropic": "claude-haiku-5-5",
}

func index(providers []catwalk.Provider) map[string]provider {
	out := make(map[string]provider, len(providers))
	for _, cp := range providers {
		p := provider{
			defaultModel: cp.DefaultSmallModelID,
			models:       make([]Model, 0, len(cp.Models)),
			byID:         make(map[string]int, len(cp.Models)),
		}
		for _, cm := range cp.Models {
			p.byID[cm.ID] = len(p.models)
			p.models = append(p.models, fromCatwalk(cm))
		}
		out[string(cp.ID)] = p
	}
	return out
}

func fromCatwalk(cm catwalk.Model) Model {
	return Model{
		ID:            cm.ID,
		Name:          cm.Name,
		ContextWindow: int(cm.ContextWindow),
		MaxOutput:     int(cm.DefaultMaxTokens),
		Thinking:      Thinking(cm.Reasoning.Thinking),
		EffortLevels:  cm.ReasoningEffortLevels(),
		DefaultEffort: cm.Reasoning.DefaultEffortLevel,
		Pricing: Pricing{
			Input:      cm.Pricing.Input,
			Output:     cm.Pricing.Output,
			CacheRead:  cm.Pricing.CacheHit,
			CacheWrite: cm.Pricing.CacheCreate,
		},
	}
}
