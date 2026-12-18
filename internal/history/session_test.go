package history

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"charm.land/fantasy"
)

// A resumed session must get back exactly the conversation the model saw:
// text, tool calls, tool results (text and error) and reasoning.
func TestSessionRoundTripKeepsEveryMessagePart(t *testing.T) {
	store := NewSessionStore(t.TempDir())
	in := Session{
		ID:           "tty-1234",
		ProviderName: "anthropic",
		ModelID:      "claude-haiku-5-5",
		Messages: []fantasy.Message{
			fantasy.NewUserMessage("what is in go.mod?"),
			{Role: fantasy.MessageRoleAssistant, Content: []fantasy.MessagePart{
				fantasy.ReasoningPart{Text: "I should read it."},
				fantasy.TextPart{Text: "Let me look."},
				fantasy.ToolCallPart{ToolCallID: "c1", ToolName: "read", Input: `{"path":"go.mod"}`},
			}},
			{Role: fantasy.MessageRoleTool, Content: []fantasy.MessagePart{
				fantasy.ToolResultPart{ToolCallID: "c1", Output: fantasy.ToolResultOutputContentText{Text: "module x"}},
				fantasy.ToolResultPart{ToolCallID: "c2", Output: fantasy.ToolResultOutputContentError{Error: errString("boom")}},
			}},
		},
		Thread: []SerializedEntry{{Type: EntryTypeUser, Content: "what is in go.mod?"}},
	}
	if err := store.Save(in); err != nil {
		t.Fatal(err)
	}
	got, ok, err := store.Load("tty-1234")
	if err != nil || !ok {
		t.Fatalf("Load = %v, %v", ok, err)
	}
	if got.SavedAt.IsZero() {
		t.Error("SavedAt not set")
	}
	if got.ID != in.ID || got.ProviderName != in.ProviderName || got.ModelID != in.ModelID {
		t.Errorf("header = %+v", got)
	}
	if !reflect.DeepEqual(got.Thread, in.Thread) {
		t.Errorf("thread = %+v", got.Thread)
	}
	if len(got.Messages) != len(in.Messages) {
		t.Fatalf("messages = %d, want %d", len(got.Messages), len(in.Messages))
	}
	for i := range in.Messages {
		if got.Messages[i].Role != in.Messages[i].Role || len(got.Messages[i].Content) != len(in.Messages[i].Content) {
			t.Fatalf("message %d = %+v, want %+v", i, got.Messages[i], in.Messages[i])
		}
		for j, want := range in.Messages[i].Content {
			if g := got.Messages[i].Content[j]; g.GetType() != want.GetType() {
				t.Errorf("message %d part %d type = %v, want %v", i, j, g.GetType(), want.GetType())
			}
		}
	}
	call, ok := fantasy.AsMessagePart[fantasy.ToolCallPart](got.Messages[1].Content[2])
	if !ok || call.ToolCallID != "c1" || call.Input != `{"path":"go.mod"}` {
		t.Errorf("tool call = %+v", got.Messages[1].Content[2])
	}
	res, ok := fantasy.AsMessagePart[fantasy.ToolResultPart](got.Messages[2].Content[0])
	if !ok {
		t.Fatalf("tool result part = %T", got.Messages[2].Content[0])
	}
	if txt, ok := res.Output.(fantasy.ToolResultOutputContentText); !ok || txt.Text != "module x" {
		t.Errorf("tool result output = %#v", res.Output)
	}
	errRes, _ := fantasy.AsMessagePart[fantasy.ToolResultPart](got.Messages[2].Content[1])
	if e, ok := errRes.Output.(fantasy.ToolResultOutputContentError); !ok || e.Error == nil || e.Error.Error() != "boom" {
		t.Errorf("error result output = %#v", errRes.Output)
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func TestSessionLoadMissingIsNotAnError(t *testing.T) {
	_, ok, err := NewSessionStore(t.TempDir()).Load("nope")
	if ok || err != nil {
		t.Errorf("Load(missing) = %v, %v; want false, nil", ok, err)
	}
}

// A file that is not a session must fail loudly, not resume half-parsed.
func TestSessionLoadCorruptFileErrors(t *testing.T) {
	store := NewSessionStore(t.TempDir())
	if err := store.Save(Session{ID: "a"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.filePath("a"), []byte(`{"id":"a","messages":[{"role":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := store.Load("a"); err == nil || ok {
		t.Errorf("Load(corrupt) = %v, %v; want an error", ok, err)
	}
}

func TestSessionIDsMapToDistinctSafeFiles(t *testing.T) {
	store := NewSessionStore(t.TempDir())
	a, b := store.filePath("../../etc/passwd"), store.filePath("tty-1")
	if a == b {
		t.Fatal("different IDs share a file")
	}
	if filepath.Dir(a) != store.dir {
		t.Errorf("ID escaped the sessions dir: %s", a)
	}
}

func TestSessionDeleteAndPrune(t *testing.T) {
	store := NewSessionStore(t.TempDir())
	for _, id := range []string{"old", "new"} {
		if err := store.Save(Session{ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	long := time.Now().Add(-sessionMaxAge - time.Hour)
	if err := os.Chtimes(store.filePath("old"), long, long); err != nil {
		t.Fatal(err)
	}
	store.PruneOld()
	if _, ok, _ := store.Load("old"); ok {
		t.Error("PruneOld kept a session past the max age")
	}
	if _, ok, _ := store.Load("new"); !ok {
		t.Error("PruneOld removed a recent session")
	}
	if err := store.Delete("new"); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete("new"); err != nil {
		t.Errorf("Delete twice = %v, want nil", err)
	}
	if _, ok, _ := store.Load("new"); ok {
		t.Error("Delete left the session")
	}
}

// Saving replaces the file whole and leaves no temp files behind, and the
// file stays private to the user.
func TestSessionSaveLeavesOnlyTheSessionFile(t *testing.T) {
	store := NewSessionStore(t.TempDir())
	for range 3 {
		if err := store.Save(Session{ID: "a"}); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(store.dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("sessions dir holds %d files, want 1", len(entries))
	}
	info, err := os.Stat(store.filePath("a"))
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("session file mode = %o, want 600", perm)
	}
}
