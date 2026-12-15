package openaicompat

import (
	"testing"

	"github.com/matteo-psnt/termwise/internal/provider"
)

func TestFilterModels(t *testing.T) {
	models := []provider.Model{
		{ID: "gpt-5.4-nano"},
		{ID: "o3-mini"},
		{ID: "chatgpt-4o-latest"},
		{ID: "text-embedding-3-small"},
		{ID: "dall-e-3"},
		{ID: "tts-1"},
	}

	got := filterModels("openai", models)
	want := []string{"gpt-5.4-nano", "o3-mini", "chatgpt-4o-latest"}
	if len(got) != len(want) {
		t.Fatalf("got %d models (%v), want %d", len(got), got, len(want))
	}
	for i, id := range want {
		if got[i].ID != id {
			t.Errorf("model %d = %q, want %q", i, got[i].ID, id)
		}
	}
}

// Every other provider serves a curated list already, so filtering it would only
// risk dropping a model the user picked.
func TestFilterModelsLeavesOtherProvidersAlone(t *testing.T) {
	models := []provider.Model{{ID: "llama3.2"}, {ID: "deepseek-chat"}}
	if got := filterModels("ollama", models); len(got) != 2 {
		t.Errorf("got %d models, want both kept", len(got))
	}
}
