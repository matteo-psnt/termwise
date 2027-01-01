package runner

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"charm.land/fantasy"

	"github.com/matteo-psnt/termwise/internal/agent/agenttest"
	"github.com/matteo-psnt/termwise/internal/provider"
)

func runTestAsk(t *testing.T, m *agenttest.Model, llmJudge bool) finalOutput {
	t.Helper()
	out, err := runAsk(context.Background(), runtimeContext{
		model:        m,
		providerName: "fake",
		modelID:      "model",
		llmJudge:     llmJudge,
	}, "prompt")
	if err != nil {
		t.Fatalf("runAsk: %v", err)
	}
	return out
}

func toolNames(call fantasy.Call) []string {
	var out []string
	for _, tool := range call.Tools {
		out = append(out, tool.GetName())
	}
	return out
}

// lastToolResult returns the text of the last tool result the model was sent,
// and whether it was an error.
func lastToolResult(t *testing.T, call fantasy.Call) (string, bool) {
	t.Helper()
	last := call.Prompt[len(call.Prompt)-1]
	for _, p := range last.Content {
		tr, ok := fantasy.AsMessagePart[fantasy.ToolResultPart](p)
		if !ok {
			continue
		}
		switch o := tr.Output.(type) {
		case fantasy.ToolResultOutputContentText:
			return o.Text, false
		case fantasy.ToolResultOutputContentError:
			return o.Error.Error(), true
		}
	}
	t.Fatalf("last message has no tool result: %#v", last)
	return "", false
}

func TestAskUsesHeadlessToolsAndProposesCommand(t *testing.T) {
	m := agenttest.New(agenttest.Step{ToolCalls: []agenttest.ToolCall{{ID: "1", Name: "command", Input: `{"content":"git status"}`}}})

	out := runTestAsk(t, m, false)

	if !out.Command || out.Content != "git status" {
		t.Fatalf("unexpected output: %#v", out)
	}
	if got, want := strings.Join(toolNames(m.Calls()[0]), ","), "read,bash,grep,glob,command"; got != want {
		t.Fatalf("expected headless tools %q, got %q", want, got)
	}
}

func TestAskFallsBackToBareText(t *testing.T) {
	out := runTestAsk(t, agenttest.New(agenttest.Step{Text: "answer"}), false)
	if out.Command || out.Content != "answer" {
		t.Fatalf("unexpected output: %#v", out)
	}
}

func TestAskEmptyReplyIsAnError(t *testing.T) {
	_, err := runAsk(context.Background(), runtimeContext{model: agenttest.New(agenttest.Step{Text: "  "})}, "prompt")
	if err == nil || !strings.Contains(err.Error(), "no final response") {
		t.Fatalf("err = %v", err)
	}
}

func TestAskJudgeDisabledFeedsBackToModel(t *testing.T) {
	cmd := "mkdir -p " + filepath.Join(t.TempDir(), "nested")
	m := agenttest.New(
		agenttest.Step{ToolCalls: []agenttest.ToolCall{{ID: "bash-1", Name: "bash", Input: mustJSON(t, map[string]string{"command": cmd})}}},
		agenttest.Step{Text: "used a safer path"},
	)

	out := runTestAsk(t, m, false)

	if out.Content != "used a safer path" {
		t.Fatalf("unexpected output: %#v", out)
	}
	text, isErr := lastToolResult(t, m.Calls()[1])
	if !isErr || !strings.Contains(text, "llm_judge is disabled") {
		t.Fatalf("tool result = %q (error=%v)", text, isErr)
	}
}

func TestAskJudgeSafeExecutesCommand(t *testing.T) {
	// A relative path: the allowlist clears writes under the temp directory,
	// and this test needs the judge to be asked.
	dir := t.TempDir()
	t.Chdir(dir)
	outFile := filepath.Join(dir, "out.txt")
	cmd := "printf ok > out.txt"
	m := agenttest.New(
		agenttest.Step{ToolCalls: []agenttest.ToolCall{{ID: "bash-1", Name: "bash", Input: mustJSON(t, map[string]string{"command": cmd})}}},
		agenttest.Step{Text: "safe"}, // the judge
		agenttest.Step{Text: "done"},
	)

	out := runTestAsk(t, m, true)

	if out.Content != "done" {
		t.Fatalf("unexpected output: %#v", out)
	}
	calls := m.Calls()
	if !strings.Contains(systemText(calls[1]), "safety classifier") {
		t.Fatalf("second call was not the judge: %q", systemText(calls[1]))
	}
	text, isErr := lastToolResult(t, calls[2])
	if isErr {
		t.Fatalf("bash failed: %q", text)
	}
	var result struct {
		ExitCode int `json:"exit_code"`
	}
	if err := json.Unmarshal([]byte(text), &result); err != nil || result.ExitCode != 0 {
		t.Fatalf("bash result %q: %v", text, err)
	}
	if data, err := os.ReadFile(outFile); err != nil || string(data) != "ok" {
		t.Fatalf("file = %q, %v", data, err)
	}
}

func TestAskJudgeUnsafeReturnsToolError(t *testing.T) {
	m := agenttest.New(
		agenttest.Step{ToolCalls: []agenttest.ToolCall{{ID: "bash-1", Name: "bash", Input: `{"command":"printf ok > out.txt"}`}}},
		agenttest.Step{Text: "unsafe"},
		agenttest.Step{Text: "blocked"},
	)

	out := runTestAsk(t, m, true)

	if out.Content != "blocked" {
		t.Fatalf("unexpected output: %#v", out)
	}
	text, isErr := lastToolResult(t, m.Calls()[2])
	if !isErr || !strings.Contains(text, "not auto-approved") {
		t.Fatalf("tool result = %q (error=%v)", text, isErr)
	}
	if _, err := os.Stat("out.txt"); err == nil {
		t.Fatal("unsafe command ran")
	}
}

func systemText(call fantasy.Call) string {
	for _, m := range call.Prompt {
		if m.Role != fantasy.MessageRoleSystem {
			continue
		}
		for _, p := range m.Content {
			if tp, ok := fantasy.AsMessagePart[fantasy.TextPart](p); ok {
				return tp.Text
			}
		}
	}
	return ""
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAskSessionIsCapped(t *testing.T) {
	if got := newAskSession(runtimeContext{model: agenttest.New()}).Config().MaxSteps; got != askMaxSteps {
		t.Errorf("MaxSteps = %d, want %d", got, askMaxSteps)
	}
}

// A script may leave stdin open, and then waiting for it never ends.
func TestAskReportsMissingSetupWithoutReadingStdin(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, p := range provider.Catalog() {
		if p.DefaultEnvVar != "" {
			t.Setenv(p.DefaultEnvVar, "")
		}
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close() //nolint:errcheck // Held open for the whole test.
	saved := os.Stdin
	os.Stdin = r
	defer func() { os.Stdin = saved }()

	done := make(chan error, 1)
	go func() { done <- Ask(context.Background(), "hi") }()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "no configuration found") {
			t.Errorf("err = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("still waiting for stdin")
	}
}
