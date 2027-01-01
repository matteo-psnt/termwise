package openaicompat

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	fopenai "charm.land/fantasy/providers/openai"
	fcompat "charm.land/fantasy/providers/openaicompat"

	"github.com/matteo-psnt/termwise/internal/provider"
)

func TestOptionsOpenAIUsesResponsesReasoning(t *testing.T) {
	co := options("openai")("gpt-5.4-nano", "low")
	v, ok := co.ProviderOptions[fopenai.Name].(*fopenai.ResponsesProviderOptions)
	if !ok {
		t.Fatalf("want Responses options, got %T", co.ProviderOptions[fopenai.Name])
	}
	if v.ReasoningEffort == nil || *v.ReasoningEffort != "low" {
		t.Errorf("effort = %v", v.ReasoningEffort)
	}
	if v.ReasoningSummary == nil {
		t.Error("no reasoning summary requested; thinking would be invisible")
	}
}

func TestOptionsNoEffortSendsNothing(t *testing.T) {
	co := options("openai")("gpt-5.4-nano", "")
	if len(co.ProviderOptions) != 0 {
		t.Errorf("options sent with no effort: %+v", co.ProviderOptions)
	}
}

func TestOutputCapFollowsTheCatalog(t *testing.T) {
	if got := options("ollama")("llama3.2:latest", "").MaxOutputTokens; got != 0 {
		t.Errorf("unknown model got cap %d, want none", got)
	}
	if got := capOutput("openai", "gpt-5.4-nano", provider.CallOptions{MaxOutputTokens: 1 << 30}).MaxOutputTokens; got <= 0 || got >= 1<<30 {
		t.Errorf("cap = %d, want the catalog's max output", got)
	}
}

// openaicompat reads its options under the provider's own name, not "openai".
func TestOptionsCompatKeyedByProviderName(t *testing.T) {
	co := options("groq")("openai/gpt-oss-120b", "high")
	if len(co.ProviderOptions) == 0 {
		t.Skip("catalog lists no effort levels for this groq model")
	}
	if _, ok := co.ProviderOptions["groq"].(*fcompat.ProviderOptions); !ok {
		t.Errorf("want options under \"groq\", got %+v", co.ProviderOptions)
	}
}

func TestListModelsFiltersOpenAI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" || r.Header.Get("Authorization") != "Bearer sk-test" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Write([]byte(`{"data":[{"id":"gpt-5"},{"id":"text-embedding-3-small"},{"id":"o3"}]}`)) //nolint:errcheck,gosec // Test server.
	}))
	defer srv.Close()

	ms, err := listModels("openai", srv.URL)(context.Background(), provider.Config{APIKey: "sk-test"})
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) != 2 {
		t.Errorf("want the two chat models, got %+v", ms)
	}
}

func TestListModelsNoAuthForOllama(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("ollama request carried an Authorization header")
		}
		w.Write([]byte(`{"data":[{"id":"llama3"}]}`)) //nolint:errcheck,gosec // Test server.
	}))
	defer srv.Close()

	ms, err := listModels("ollama", srv.URL)(context.Background(), provider.Config{})
	if err != nil || len(ms) != 1 {
		t.Fatalf("ms=%+v err=%v", ms, err)
	}
}

// The setup screen asks for the server's address, which has no /v1.
func TestOllamaAddressGetsTheAPIPath(t *testing.T) {
	for _, p := range compatProviders {
		for in, want := range map[string]string{
			"":                           "",
			"http://box:11434":           "http://box:11434/v1",
			"http://box:11434/":          "http://box:11434/v1",
			"http://box:11434/v1":        "http://box:11434/v1",
			"https://host/ollama/api/v1": "https://host/ollama/api/v1",
		} {
			if !p.noAuth {
				want = in
			}
			if got := p.withAPIPath(provider.Config{BaseURL: in}).BaseURL; got != want {
				t.Errorf("%s %q -> %q, want %q", p.name, in, got, want)
			}
		}
	}
}
