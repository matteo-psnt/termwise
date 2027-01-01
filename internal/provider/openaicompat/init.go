package openaicompat

import (
	"context"
	"net/url"
	"strings"

	"charm.land/fantasy"

	"github.com/matteo-psnt/termwise/internal/provider"
)

// compatProvider describes one OpenAI-compatible endpoint. Slice order
// determines display order in the registry.
type compatProvider struct {
	name          string
	displayName   string
	defaultEnvVar string
	defaultURL    string
	noAuth        bool
}

var compatProviders = []compatProvider{
	{name: "openai", displayName: "OpenAI", defaultEnvVar: "OPENAI_API_KEY", defaultURL: "https://api.openai.com/v1"},
	{name: "groq", displayName: "Groq", defaultEnvVar: "GROQ_API_KEY", defaultURL: "https://api.groq.com/openai/v1"},
	{name: "deepseek", displayName: "DeepSeek", defaultEnvVar: "DEEPSEEK_API_KEY", defaultURL: "https://api.deepseek.com"},
	{name: "openrouter", displayName: "OpenRouter", defaultEnvVar: "OPENROUTER_API_KEY", defaultURL: "https://openrouter.ai/api/v1"},
	{name: "ollama", displayName: "Ollama (local)", defaultEnvVar: "", defaultURL: "http://localhost:11434/v1", noAuth: true},
}

// Register adds every OpenAI-compatible provider to the registry, in display order.
func Register() {
	for _, p := range compatProviders {
		provider.Register(provider.Info{
			Name:          p.name,
			DisplayName:   p.displayName,
			DefaultEnvVar: p.defaultEnvVar,
			NoAuth:        p.noAuth,
			NewModel: func(cfg provider.Config) (fantasy.LanguageModel, error) {
				return newModel(p.name, p.defaultURL, p.withAPIPath(cfg))
			},
			ListModels: func(ctx context.Context, cfg provider.Config) ([]provider.Model, error) {
				return listModels(p.name, p.defaultURL)(ctx, p.withAPIPath(cfg))
			},
			Options: options(p.name),
		})
	}
}

// withAPIPath completes the base URL of a self-hosted server given as just its
// address, http://localhost:11434, with the path its API lives under.
func (p compatProvider) withAPIPath(cfg provider.Config) provider.Config {
	u, err := url.Parse(cfg.BaseURL)
	if p.noAuth && err == nil && u.Host != "" && strings.Trim(u.Path, "/") == "" {
		u.Path = "/v1"
		cfg.BaseURL = u.String()
	}
	return cfg
}
