package anthropic

import "github.com/matteo-psnt/termwise/internal/provider"

// Register adds Anthropic to the provider registry.
func Register() {
	provider.Register(provider.Info{
		Name:          "anthropic",
		DisplayName:   "Anthropic",
		DefaultEnvVar: "ANTHROPIC_API_KEY",
		NewModel:      newModel,
		ListModels:    listModels,
		Options:       options,
		MarkCache:     markCache,
	})
}
