package agentui

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"charm.land/fantasy"

	"github.com/matteo-psnt/termwise/internal/history"
	_ "github.com/matteo-psnt/termwise/internal/provider/builtin"
	"github.com/matteo-psnt/termwise/internal/testenv"
)

func writeResumeConfig(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	cfg := "selected_provider = \"anthropic\"\n\n[providers.anthropic]\nmodel = \"claude-haiku-5-5\"\n\n[providers.openai]\nmodel = \"gpt-5.5\"\n"
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	testenv.Isolate(t) // the model catalog's cache lives in HOME
	t.Setenv("ANTHROPIC_API_KEY", "test-key")
	t.Setenv("OPENAI_API_KEY", "test-key")
	return path
}

// A resumed conversation continues on the model it was having, not on
// whatever is selected today.
func TestResumeSwitchesToTheSessionsModel(t *testing.T) {
	m := newEventTestModel(t)
	m.cfgPath = writeResumeConfig(t)
	m.active.provider, m.active.id = "anthropic", "claude-haiku-5-5"

	m.resumeModel(&history.Session{ProviderName: "openai", ModelID: "gpt-5.5"})
	if m.active.provider != "openai" || m.active.id != "gpt-5.5" || m.active.client == nil {
		t.Errorf("after resume: %s/%s (model %v), want openai/gpt-5.5", m.active.provider, m.active.id, m.active.client)
	}
}

// When the session's provider is not set up any more, the current model
// stays and the thread says why.
func TestResumeOnAMissingProviderKeepsTheCurrentModel(t *testing.T) {
	m := newEventTestModel(t)
	m.cfgPath = writeResumeConfig(t)
	m.active.provider, m.active.id = "anthropic", "claude-haiku-5-5"

	m.resumeModel(&history.Session{ProviderName: "groq", ModelID: "some-model"})
	if m.active.provider != "anthropic" || m.active.id != "claude-haiku-5-5" {
		t.Errorf("switched to %s/%s", m.active.provider, m.active.id)
	}
	if len(m.thread) == 0 {
		t.Fatal("no notice in the thread")
	}
	notice, ok := m.thread[len(m.thread)-1].(SystemEntry)
	if !ok || !strings.Contains(notice.Content, "some-model") || !strings.Contains(notice.Content, "claude-haiku-5-5") {
		t.Errorf("notice = %#v, want one naming both models", m.thread[len(m.thread)-1])
	}
}

func TestSessionToResume(t *testing.T) {
	const explain = history.ExplainSuffix
	tests := []struct {
		name  string
		saved []string
		cfg   openProgramConfig
		auto  bool
		want  string // "" starts fresh
	}{
		{name: "not asked to resume", saved: []string{"mine"}, cfg: openProgramConfig{sessionID: "mine"}},
		{name: "own session over another terminal's", saved: []string{"mine", "other"}, cfg: openProgramConfig{sessionID: "mine", forceResume: true}, want: "mine"},
		{name: "new terminal takes the latest", saved: []string{"other"}, cfg: openProgramConfig{sessionID: "mine", forceResume: true}, want: "other"},
		{name: "no session id takes the latest", saved: []string{"other"}, cfg: openProgramConfig{forceResume: true}, want: "other"},
		{name: "agent skips explain", saved: []string{"other", "x" + explain}, cfg: openProgramConfig{forceResume: true}, want: "other"},
		{name: "explain skips agent", saved: []string{"x" + explain, "other"}, cfg: openProgramConfig{mode: modeExplain, forceResume: true}, want: "x" + explain},
		{name: "nothing of this mode", saved: []string{"other"}, cfg: openProgramConfig{mode: modeExplain, forceResume: true}},
		{name: "nothing saved", cfg: openProgramConfig{sessionID: "mine", forceResume: true}},
		{name: "auto_resume takes its own", saved: []string{"mine", "other"}, cfg: openProgramConfig{sessionID: "mine"}, auto: true, want: "mine"},
		{name: "auto_resume ignores other terminals", saved: []string{"other"}, cfg: openProgramConfig{sessionID: "mine"}, auto: true},
		{name: "--resume with auto_resume on", saved: []string{"other"}, cfg: openProgramConfig{sessionID: "mine", forceResume: true}, auto: true, want: "other"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := history.NewSessionStore(t.TempDir())
			for _, id := range tt.saved {
				if err := store.Save(history.Session{ID: id}); err != nil {
					t.Fatal(err)
				}
			}
			got := ""
			if s := sessionToResume(store, tt.cfg, tt.auto); s != nil {
				got = s.ID
			}
			if got != tt.want {
				t.Errorf("resumed %q, want %q", got, tt.want)
			}
		})
	}
}

// A terminal whose own session file is damaged gets the latest one instead.
func TestSessionToResumeSkipsACorruptOwnSession(t *testing.T) {
	dir := t.TempDir()
	store := history.NewSessionStore(dir)
	if err := store.Save(history.Session{ID: "mine"}); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(dir, "*", "*.json"))
	if err != nil || len(files) != 1 {
		t.Fatalf("session files = %v, %v", files, err)
	}
	if err := os.WriteFile(files[0], []byte(`{"id":"mine",`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(history.Session{ID: "other"}); err != nil {
		t.Fatal(err)
	}
	s := sessionToResume(store, openProgramConfig{sessionID: "mine", forceResume: true}, false)
	if s == nil || s.ID != "other" {
		t.Errorf("resumed %+v, want other", s)
	}
}

// A session picked up from another terminal comes back whole, and continuing
// it leaves that terminal's copy alone.
func TestResumeFromAnotherTerminalSavesUnderThisOne(t *testing.T) {
	cfgPath := writeResumeConfig(t)
	store := history.NewSessionStore(t.TempDir())
	if err := store.Save(history.Session{
		ID: "other", ProviderName: "openai", ModelID: "gpt-5.5",
		Messages: []fantasy.Message{fantasy.NewUserMessage("hello")},
		Thread:   []history.SerializedEntry{{Type: history.EntryTypeUser, Content: "hello"}},
	}); err != nil {
		t.Fatal(err)
	}
	resume := func(id string) Model {
		return newModel(modelConfig{
			providerName:   "anthropic",
			modelID:        "claude-haiku-5-5",
			cfgPath:        cfgPath,
			sessionID:      id,
			sessionStore:   store,
			initialSession: sessionToResume(store, openProgramConfig{sessionID: id, forceResume: true}, false),
		})
	}
	continueAndSave := func(m Model) {
		m.session.SetHistory(append(m.session.History(), fantasy.NewUserMessage("more")))
		m.saveSession()
	}

	m := resume("mine")
	if m.active.provider != "openai" || m.active.id != "gpt-5.5" || m.active.client == nil {
		t.Errorf("resumed on %s/%s, want openai/gpt-5.5", m.active.provider, m.active.id)
	}
	if len(m.thread) != 1 || m.thread[0] != (UserEntry{Content: "hello"}) {
		t.Errorf("thread = %#v", m.thread)
	}
	continueAndSave(m)
	if s, _, err := store.Load("mine"); err != nil || len(s.Messages) != 2 || s.ModelID != "gpt-5.5" {
		t.Errorf("own session = %+v, %v; want both messages on gpt-5.5", s, err)
	}

	// Without an ID there is nowhere of its own to save, so nothing changes.
	if err := store.Delete("mine"); err != nil {
		t.Fatal(err)
	}
	continueAndSave(resume(""))
	if s, ok := store.Latest(false); !ok || s.ID != "other" || len(s.Messages) != 1 {
		t.Errorf("latest = %+v, want the other terminal's session unchanged", s)
	}
}

// Every entry of the conversation survives a save; system notices do not.
func TestSavedThreadLeavesOutSystemEntries(t *testing.T) {
	conversation := []ThreadEntry{
		UserEntry{Content: "q"},
		ToolEntry{Name: "read", Detail: "go.mod", Done: true, Output: "module x"},
		AssistantEntry{Content: "a"},
		CommandEntry{Content: "ls"},
		ErrorEntry{Content: "boom"},
	}
	thread := append([]ThreadEntry{SystemEntry{Content: "Config warnings:"}}, conversation...)
	thread = append(thread, SystemEntry{Content: "Theme set to x."})
	if got := deserializeThread(serializeThread(thread)); !reflect.DeepEqual(got, conversation) {
		t.Errorf("restored thread = %#v", got)
	}
}
