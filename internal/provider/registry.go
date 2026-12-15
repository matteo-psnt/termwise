package provider

import (
	"context"
	"fmt"

	"charm.land/fantasy"
)

// Factory constructs an AgentClient for a provider from a resolved Config.
type Factory func(Config) (AgentClient, error)

// CallOptions are the per-request settings a provider derives from the model
// and the configured reasoning effort.
type CallOptions struct {
	ProviderOptions fantasy.ProviderOptions
	MaxOutputTokens int64
}

// Info is a registered built-in provider. Carries display metadata plus the
// factory used to construct a client.
type Info struct {
	Name          string
	DisplayName   string
	DefaultEnvVar string // empty for providers that need no API key (e.g. Ollama)
	// NoAuth reports that the provider doesn't authenticate via credentials;
	// its only user-facing config knob is a base URL. UI flows skip the
	// auth-method picker and prompt for a URL directly. True for self-hosted
	// endpoints like Ollama.
	NoAuth  bool
	Factory Factory

	// NewModel builds the fantasy language model the agent runs on.
	NewModel func(Config) (fantasy.LanguageModel, error)
	// ListModels asks the provider which model IDs it serves.
	ListModels func(context.Context, Config) ([]Model, error)
	// Options returns the request settings for a model at an effort level
	// ("" means reasoning off).
	Options func(modelID, effort string) CallOptions
	// MarkCache returns a copy of msgs with a prompt-cache breakpoint on the
	// last message. Nil for providers that cache without being asked.
	MarkCache func(msgs []fantasy.Message) []fantasy.Message
}

var (
	registry = map[string]Info{}
	order    []string
)

// Register adds a built-in provider. Intended to be called from package init().
// Panics on duplicate registration — that's a programming error, not a runtime
// condition.
func Register(info Info) {
	if info.Name == "" {
		panic("provider.Register: Name is required")
	}
	if info.Factory == nil {
		panic("provider.Register: Factory is required for " + info.Name)
	}
	if _, exists := registry[info.Name]; exists {
		panic("provider.Register: duplicate registration for " + info.Name)
	}
	registry[info.Name] = info
	order = append(order, info.Name)
}

// Lookup returns the registered Info for a provider name.
func Lookup(name string) (Info, bool) {
	info, ok := registry[name]
	return info, ok
}

// HasNoAuth reports whether the named provider runs without credentials.
// Returns false for unknown providers.
func HasNoAuth(name string) bool {
	info, ok := Lookup(name)
	return ok && info.NoAuth
}

// Catalog returns all registered providers in registration order.
func Catalog() []Info {
	out := make([]Info, len(order))
	for i, name := range order {
		out[i] = registry[name]
	}
	return out
}

// Names returns the names of all registered providers in registration order.
func Names() []string {
	out := make([]string, len(order))
	copy(out, order)
	return out
}

// NewModel builds the fantasy language model for the named provider.
func NewModel(name string, cfg Config) (fantasy.LanguageModel, error) {
	info, ok := Lookup(name)
	if !ok || info.NewModel == nil {
		return nil, fmt.Errorf("unknown provider %q — registered: %v", name, Names())
	}
	return info.NewModel(cfg)
}

// ListModels asks the named provider which models it serves.
func ListModels(ctx context.Context, name string, cfg Config) ([]Model, error) {
	info, ok := Lookup(name)
	if !ok || info.ListModels == nil {
		return nil, fmt.Errorf("unknown provider %q — registered: %v", name, Names())
	}
	return info.ListModels(ctx, cfg)
}

// Options returns the request settings for a model on the named provider.
func Options(name, modelID, effort string) CallOptions {
	info, ok := Lookup(name)
	if !ok || info.Options == nil {
		return CallOptions{}
	}
	return info.Options(modelID, effort)
}

// MarkCache applies the named provider's prompt-cache breakpoint, if it has one.
func MarkCache(name string, msgs []fantasy.Message) []fantasy.Message {
	info, ok := Lookup(name)
	if !ok || info.MarkCache == nil {
		return msgs
	}
	return info.MarkCache(msgs)
}

// NewClient constructs a client for the named provider via its registered factory.
func NewClient(name string, cfg Config) (AgentClient, error) {
	info, ok := Lookup(name)
	if !ok {
		return nil, fmt.Errorf("unknown provider %q — registered: %v", name, Names())
	}
	return info.Factory(cfg)
}
