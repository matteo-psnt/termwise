package openaicompat

import (
	"strings"

	"github.com/matteo-psnt/termwise/internal/provider"
)

// filterModels applies per-provider filtering to remove noisy/irrelevant models.
// Only openai gets filtered — other providers return curated lists already.
func filterModels(providerName string, models []provider.Model) []provider.Model {
	if providerName != "openai" {
		return models
	}
	// Keep only chat-capable model families; drop embeddings, TTS, image, legacy, etc.
	keepPrefixes := []string{"gpt-", "o1", "o3", "o4", "chatgpt-"}
	var out []provider.Model
	for _, m := range models {
		for _, prefix := range keepPrefixes {
			if strings.HasPrefix(m.ID, prefix) {
				out = append(out, m)
				break
			}
		}
	}
	return out
}
