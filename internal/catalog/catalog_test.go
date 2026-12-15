package catalog

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"charm.land/catwalk/v3/pkg/catwalk"
)

// useTempCache points the cache at a temp dir and resets the loaded data, so
// each test starts from whatever it writes there (or the embedded snapshot).
func useTempCache(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "catalog.json")
	origPath := cachePath
	cachePath = func() (string, error) { return path, nil }
	reset := func() {
		mu.Lock()
		current = nil
		mu.Unlock()
		loadOnce = sync.Once{}
	}
	reset()
	t.Cleanup(func() {
		cachePath = origPath
		reset()
	})
	return path
}

func TestEmbeddedSnapshotKnowsOurProviders(t *testing.T) {
	useTempCache(t)
	for _, p := range []string{"anthropic", "openai", "groq", "deepseek"} {
		if len(Models(p)) == 0 {
			t.Errorf("no models for %s in the embedded snapshot", p)
		}
		if DefaultModel(p) == "" {
			t.Errorf("no default model for %s", p)
		}
	}
	if len(Models("ollama")) != 0 {
		t.Error("ollama should have no catalog entry; its models are listed live")
	}
}

func TestLookupHaiku45(t *testing.T) {
	useTempCache(t)
	md, ok := Lookup("anthropic", "claude-haiku-4-5-20251001")
	if !ok {
		t.Fatal("haiku 4.5 missing from the embedded snapshot")
	}
	if md.ContextWindow != 200_000 {
		t.Errorf("context window = %d, want 200000", md.ContextWindow)
	}
	// Haiku 4.5 reasons on a token budget, not an effort level.
	if md.Thinking != ThinkingToggleable {
		t.Errorf("thinking = %q, want toggleable", md.Thinking)
	}
	if md.SupportsEffort() {
		t.Error("haiku 4.5 should not report effort levels")
	}
}

func TestLookupUnknown(t *testing.T) {
	useTempCache(t)
	if _, ok := Lookup("anthropic", "no-such-model"); ok {
		t.Error("unknown model found")
	}
	if _, ok := Lookup("no-such-provider", "x"); ok {
		t.Error("unknown provider found")
	}
}

func fakeProviders(modelID string) []catwalk.Provider {
	return []catwalk.Provider{{
		ID:                  "anthropic",
		Name:                "Anthropic",
		DefaultSmallModelID: modelID,
		Models: []catwalk.Model{{
			ID:            modelID,
			Name:          "Test Model",
			ContextWindow: 123_456,
			Reasoning: catwalk.Reasoning{
				Thinking:           catwalk.ThinkingToggleable,
				EffortLevels:       catwalk.NewEffortLevels("low", "high"),
				DefaultEffortLevel: "low",
			},
		}},
	}}
}

func TestCacheTakesPrecedenceOverEmbedded(t *testing.T) {
	path := useTempCache(t)
	raw, err := json.Marshal(cacheFile{FetchedAt: time.Now(), Providers: fakeProviders("cached-model")})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	md, ok := Lookup("anthropic", "cached-model")
	if !ok || md.ContextWindow != 123_456 {
		t.Fatalf("cached model not served: %+v ok=%v", md, ok)
	}
	if !md.SupportsEffort() || md.DefaultEffort != "low" {
		t.Errorf("effort levels not carried over: %+v", md)
	}
}

func TestCorruptCacheFallsBackToEmbedded(t *testing.T) {
	path := useTempCache(t)
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := Lookup("anthropic", "claude-haiku-4-5-20251001"); !ok {
		t.Error("corrupt cache should fall back to the embedded snapshot")
	}
}

func TestRefreshWritesCacheAndSwapsData(t *testing.T) {
	path := useTempCache(t)
	body, err := json.Marshal(fakeProviders("fresh-model"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v3/providers" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("ETag", `"server-tag"`)
		w.Write(body) //nolint:errcheck,gosec // Test server.
	}))
	defer srv.Close()

	if err := refresh(context.Background(), srv.URL); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if _, ok := Lookup("anthropic", "fresh-model"); !ok {
		t.Error("refreshed data not in use by this process")
	}
	cf, ok := loadCacheFile()
	if !ok || cf.ETag != `"server-tag"` || len(cf.Providers) != 1 {
		t.Fatalf("cache not written: %+v ok=%v (%s)", cf, ok, path)
	}
}

func TestRefreshNotModifiedKeepsCache(t *testing.T) {
	path := useTempCache(t)
	old := time.Now().Add(-48 * time.Hour)
	if err := writeCache(cacheFile{ETag: "abc", FetchedAt: old, Providers: fakeProviders("kept-model")}); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("If-None-Match"); got != "abc" {
			t.Errorf("If-None-Match = %q, want the cached ETag", got)
		}
		w.WriteHeader(http.StatusNotModified)
	}))
	defer srv.Close()

	if err := refresh(context.Background(), srv.URL); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	cf, ok := loadCacheFile()
	if !ok || len(cf.Providers) != 1 || cf.Providers[0].Models[0].ID != "kept-model" {
		t.Fatalf("304 should keep the cached providers: %+v", cf)
	}
	if !cf.FetchedAt.After(old) {
		t.Error("304 should bump the fetch time")
	}
	if fi, err := os.Stat(path); err != nil || time.Since(fi.ModTime()) > time.Minute {
		t.Error("304 should rewrite the file so its mtime marks the check")
	}
}

func TestAnthropicDefaultIsHaiku55(t *testing.T) {
	if got := DefaultModel("anthropic"); got != "claude-haiku-5-5" {
		t.Errorf("DefaultModel(anthropic) = %q", got)
	}
}
