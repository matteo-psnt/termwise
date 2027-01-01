package runner

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/matteo-psnt/termwise/internal/agent/agenttest"
	"github.com/matteo-psnt/termwise/internal/history"
	"github.com/matteo-psnt/termwise/internal/testenv"
)

// captureStdout runs fn with os.Stdout redirected and returns what it wrote.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = old }()
	done := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		done <- string(b)
	}()
	fn()
	_ = w.Close()
	return <-done
}

const hostile = "rm -rf build\x1b]52;c;ZXZpbA==\x07"

// Piped or captured, a proposed command comes out byte for byte: a script
// may run it. On a terminal its control characters are shown, not obeyed.
func TestFinalCommandIsExactWhenPipedAndSafeOnATerminal(t *testing.T) {
	piped := captureStdout(t, func() {
		_ = writeFinalOutput(finalOutput{Command: true, Content: hostile}, false, "terminal")
	})
	if piped != hostile+"\n" {
		t.Errorf("piped = %q, want the exact command", piped)
	}
	onTTY := captureStdout(t, func() {
		_ = writeFinalOutput(finalOutput{Command: true, Content: hostile}, true, "terminal")
	})
	if strings.Contains(onTTY, "\x1b]52") || strings.Contains(onTTY, "\x07") {
		t.Errorf("terminal output kept a live escape: %q", onTTY)
	}
	if !strings.Contains(onTTY, "rm -rf build") {
		t.Errorf("terminal output lost the command: %q", onTTY)
	}
}

// Piped text is the model's text unrendered; on a terminal it is rendered
// markdown with no live escapes from the model.
func TestFinalTextIsPlainWhenPipedAndRenderedOnATerminal(t *testing.T) {
	text := "# Title\n\nUse `go test`.\x1b[2J"
	piped := captureStdout(t, func() { _ = writeFinalOutput(finalOutput{Content: text}, false, "terminal") })
	if piped != text+"\n" {
		t.Errorf("piped = %q, want the raw text", piped)
	}
	onTTY := captureStdout(t, func() { _ = writeFinalOutput(finalOutput{Content: text}, true, "nord") })
	if strings.Contains(onTTY, "\x1b[2J") {
		t.Errorf("terminal output kept the model's clear-screen: %q", onTTY)
	}
	if strings.Contains(onTTY, "# Title") || !strings.Contains(onTTY, "Title") {
		t.Errorf("terminal output not rendered as markdown: %q", onTTY)
	}
}

// withStdin runs fn with os.Stdin replaced by a pipe holding data.
func withStdin(t *testing.T, data string, fn func()) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		_, _ = w.WriteString(data)
		_ = w.Close()
	}()
	old := os.Stdin
	os.Stdin = r
	defer func() { os.Stdin = old; _ = r.Close() }()
	fn()
}

func TestPipedStdinIsAppendedToThePrompt(t *testing.T) {
	withStdin(t, "diff --git a/x b/x\n+line\n\n", func() {
		got, err := appendPromptStdin("summarise this")
		if err != nil {
			t.Fatal(err)
		}
		if want := "summarise this\n\ndiff --git a/x b/x\n+line"; got != want {
			t.Errorf("prompt = %q, want %q", got, want)
		}
	})
	for _, blank := range []string{"", "\n", "\n\n"} {
		withStdin(t, blank, func() {
			if got, _ := appendPromptStdin("just this"); got != "just this" {
				t.Errorf("pipe holding only %q changed the prompt to %q", blank, got)
			}
		})
	}
}

// Every tw ask run is logged with what it produced: text, a command, or the
// error it ended on.
func TestAskExchangesAreLoggedByKind(t *testing.T) {
	cfgPath := testenv.Isolate(t)
	rt := runtimeContext{providerName: "fake", modelID: "m1"}
	logAskExchange(rt, "q text", finalOutput{Content: "an answer"}, nil)
	logAskExchange(rt, "q cmd", finalOutput{Command: true, Content: "ls"}, nil)
	logAskExchange(rt, "q err", finalOutput{}, errors.New("rate limited"))

	got, err := history.NewExchangeLog(filepath.Dir(cfgPath)).Load()
	if err != nil {
		t.Fatal(err)
	}
	want := []struct{ prompt, kind, resp string }{
		{"q text", history.ExchangeKindText, "an answer"},
		{"q cmd", history.ExchangeKindCommand, "ls"},
		{"q err", history.ExchangeKindError, "rate limited"},
	}
	if len(got) != len(want) {
		t.Fatalf("logged %d exchanges, want %d", len(got), len(want))
	}
	for i, w := range want {
		g := got[i]
		if g.Prompt != w.prompt || g.Kind != w.kind || g.Response != w.resp || g.Provider != "fake" || g.Model != "m1" {
			t.Errorf("exchange %d = %+v, want %+v", i, g, w)
		}
	}
}

// A model that fails or never answers ends the run with an error rather
// than hanging or printing nothing.
func TestAskSurfacesModelFailureAndTimeout(t *testing.T) {
	_, err := runAsk(context.Background(), runtimeContext{model: agenttest.New(agenttest.Step{Err: errors.New("overloaded")})}, "q")
	if err == nil || !strings.Contains(err.Error(), "overloaded") {
		t.Errorf("failed step: err = %v, want the model's error", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err = runAsk(ctx, runtimeContext{model: agenttest.New(agenttest.Step{Block: true})}, "q")
	if err == nil {
		t.Error("blocked model: want an error once the run times out")
	}
}
