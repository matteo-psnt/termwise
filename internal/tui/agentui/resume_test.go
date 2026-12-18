package agentui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/matteo-psnt/termwise/internal/history"
	_ "github.com/matteo-psnt/termwise/internal/provider/builtin"
)

func writeResumeConfig(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	cfg := "selected_provider = \"anthropic\"\n\n[providers.anthropic]\nmodel = \"claude-haiku-5-5\"\n\n[providers.openai]\nmodel = \"gpt-5.5\"\n"
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ANTHROPIC_API_KEY", "test-key")
	t.Setenv("OPENAI_API_KEY", "test-key")
	return path
}

// A resumed conversation continues on the model it was having, not on
// whatever is selected today.
func TestResumeSwitchesToTheSessionsModel(t *testing.T) {
	m := newEventTestModel(t)
	m.cfgPath = writeResumeConfig(t)
	m.providerName, m.modelID = "anthropic", "claude-haiku-5-5"

	m.resumeModel(&history.Session{ProviderName: "openai", ModelID: "gpt-5.5"})
	if m.providerName != "openai" || m.modelID != "gpt-5.5" || m.model == nil {
		t.Errorf("after resume: %s/%s (model %v), want openai/gpt-5.5", m.providerName, m.modelID, m.model)
	}
}

// When the session's provider is not set up any more, the current model
// stays and the thread says why.
func TestResumeOnAMissingProviderKeepsTheCurrentModel(t *testing.T) {
	m := newEventTestModel(t)
	m.cfgPath = writeResumeConfig(t)
	m.providerName, m.modelID = "anthropic", "claude-haiku-5-5"

	m.resumeModel(&history.Session{ProviderName: "groq", ModelID: "some-model"})
	if m.providerName != "anthropic" || m.modelID != "claude-haiku-5-5" {
		t.Errorf("switched to %s/%s", m.providerName, m.modelID)
	}
	if len(m.thread) == 0 {
		t.Fatal("no notice in the thread")
	}
	notice, ok := m.thread[len(m.thread)-1].(SystemEntry)
	if !ok || !strings.Contains(notice.Content, "some-model") || !strings.Contains(notice.Content, "claude-haiku-5-5") {
		t.Errorf("notice = %#v, want one naming both models", m.thread[len(m.thread)-1])
	}
}
