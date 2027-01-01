package agentui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/matteo-psnt/termwise/internal/agent"
	"github.com/matteo-psnt/termwise/internal/theme"
)

// Width 0 keeps these tests about structure rather than wrapping.
func testRenderer() Renderer { return newRenderer(true, theme.Get("nord"), 0) }

// indentOf reports the leading-space count of a rendered line, ignoring colour.
func indentOf(line string) int {
	plain := ansi.Strip(line)
	return len(plain) - len(strings.TrimLeft(plain, " "))
}

// A call reads as Claude Code draws it: the call, then its result under a
// corner; a shell command keeps the first lines of its output there.
func TestToolRows(t *testing.T) {
	r := testRenderer()
	for _, tc := range []struct {
		name string
		e    ToolEntry
		want []string
	}{
		{"running", ToolEntry{Name: "read", Detail: "a.go"}, []string{"⏺ Read(a.go)"}},
		{"read", ToolEntry{Name: "read", Detail: "a.go", Done: true, Output: "1\n2\n3\n[truncated — showing lines 1–3]"}, []string{"⏺ Read(a.go)", "  ⎿  Read 3 lines"}},
		{"glob", ToolEntry{Name: "glob", Detail: "*.go", Done: true, Output: "Found 7 files\na.go"}, []string{"⏺ Glob(*.go)", "  ⎿  Found 7 files"}},
		{"glob none", ToolEntry{Name: "glob", Detail: "*.rs", Done: true, Output: "No files found"}, []string{"⏺ Glob(*.rs)", "  ⎿  No files found"}},
		{"grep content", ToolEntry{Name: "grep", Detail: "x", Done: true, Output: "a.go:1:x\n--\nb.go:9:x"}, []string{"⏺ Grep(x)", "  ⎿  Found 2 matches"}},
		{"grep count", ToolEntry{Name: "grep", Detail: "x", Done: true, Output: "a.go:3\n\nFound 3 total matches across 1 file."}, []string{"⏺ Grep(x)", "  ⎿  Found 3 matches"}},
		{"grep one", ToolEntry{Name: "grep", Detail: "x", Done: true, Output: "a.go:1:x"}, []string{"⏺ Grep(x)", "  ⎿  Found 1 match"}},
		{"bash", ToolEntry{Name: "bash", Detail: "ls", Done: true, Output: "a\nb\nc\nd\ne"}, []string{"⏺ Bash(ls)", "  ⎿  a", "     b", "     c", "     … +2 lines"}},
		{"bash quiet", ToolEntry{Name: "bash", Detail: "true", Done: true}, []string{"⏺ Bash(true)", "  ⎿  (No output)"}},
		{"error", ToolEntry{Name: "read", Detail: "x", Done: true, IsError: true, Output: "error: no such file\nmore"}, []string{"⏺ Read(x)", "  ⎿  no such file…"}},
		{"bash failing", ToolEntry{Name: "bash", Detail: "go test", Done: true, IsError: true, Output: "--- FAIL: TestX\nwant 1\ngot 2\nFAIL"}, []string{"⏺ Bash(go test)", "  ⎿  --- FAIL: TestX", "     want 1", "     got 2", "     … +1 lines"}},
		{"stopped", ToolEntry{Name: "bash", Detail: "sleep 9", Done: true, Stopped: true}, []string{"⏺ Bash(sleep 9)", "  ⎿  Interrupted"}},
		{"loaded, no output", ToolEntry{Name: "read", Detail: "a.go", Done: true}, []string{"⏺ Read(a.go)"}},
	} {
		got := strings.Split(ansi.Strip(tc.e.render(r)), "\n")
		if strings.Join(got, "|") != strings.Join(tc.want, "|") {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

// A multi-line entry stays aligned under the text of its first line, not under
// the sigil.
func TestMultiLineEntriesHangFromTheSigil(t *testing.T) {
	lines := strings.Split(ansi.Strip(testRenderer().RenderThread([]ThreadEntry{
		UserEntry{Content: "line one\nline two\nline three"},
	}, nil)), "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d lines, want 3: %q", len(lines), lines)
	}
	for i, ln := range lines[1:] {
		if got := indentOf(ln); got != 2 {
			t.Errorf("continuation line %d indent = %d, want 2 (%q)", i+1, got, ln)
		}
	}
}

func TestEmptyThreadRendersNothing(t *testing.T) {
	if got := testRenderer().RenderThread(nil, nil); got != "" {
		t.Errorf("RenderThread(nil) = %q", got)
	}
}

// A gated bash command is announced once, when the model calls it. Approval
// and execution must not announce it again — the LLM judge path once made
// every auto-approved command appear twice in the thread.
func TestGatedToolCallIsAnnouncedOnlyOnce(t *testing.T) {
	m := newEventTestModel(t)
	reply := make(chan agent.Decision, 1)
	m = applyAll(m,
		agent.ToolStart{ID: "1", Name: "bash", Detail: "find src -name '*.js'"},
		agent.NeedsApproval{ID: "1", Command: "find src -name '*.js'", Reply: reply},
	)
	gotModel, _ := m.approvePendingBash()
	m = applyAll(gotModel.(Model), agent.ToolEnd{ID: "1", Name: "bash", Output: "src/server.js"})

	calls := 0
	for _, e := range m.thread {
		if _, ok := e.(ToolEntry); ok {
			calls++
		}
	}
	if calls != 1 {
		t.Errorf("gated command announced %d times, want 1", calls)
	}
	if d := <-reply; !d.Approved {
		t.Error("approval not sent")
	}
}

// Parallel calls finish in any order; each result must land in its call's row.
func TestParallelToolResultsLandUnderTheirCalls(t *testing.T) {
	m := applyAll(newEventTestModel(t),
		agent.ToolStart{ID: "a", Name: "read", Detail: "a.go"},
		agent.ToolStart{ID: "b", Name: "read", Detail: "b.go"},
		agent.ToolEnd{ID: "b", Name: "read", Output: "B"},
		agent.ToolEnd{ID: "a", Name: "read", Output: "A"},
	)
	var got []string
	for _, e := range m.thread {
		if e, ok := e.(ToolEntry); ok {
			got = append(got, e.ID+" "+e.Output)
		}
	}
	if strings.Join(got, ", ") != "a A, b B" {
		t.Errorf("thread order = %v", got)
	}
}

// glamour's stock style configs prefix H2-H6 with their literal markdown, which
// used to leak "## " into the rendered thread and forced a workaround into the
// system prompt.
func TestMarkdownHeadingsRenderWithoutLiteralHashes(t *testing.T) {
	for _, dark := range []bool{false, true} {
		r := newRenderer(dark, theme.Get("nord"), 0)
		out := ansi.Strip(renderMarkdown("# One\n\n## Two\n\n### Three\n\nbody\n", r.glamour))
		for _, bad := range []string{"## ", "### "} {
			if strings.Contains(out, bad) {
				t.Errorf("dark=%v: rendered markdown still contains %q:\n%s", dark, bad, out)
			}
		}
	}
}

// Long prose used to be clipped mid-word at the right edge rather than wrapped:
// the renderer was built with WithWordWrap(0) and nothing else wrapped, so the
// tail of every long paragraph was simply not drawn.
func TestLongProseWrapsToTheRenderWidth(t *testing.T) {
	const width = 40
	r := newRenderer(true, theme.Get("nord"), width)

	long := "Essentially it is a simple session manager that keeps track of " +
		"logged-in users and automatically expires them after thirty minutes."
	out := ansi.Strip(renderMarkdown(long, r.glamour))

	var longest int
	for _, line := range strings.Split(out, "\n") {
		if n := len([]rune(strings.TrimRight(line, " "))); n > longest {
			longest = n
		}
	}
	if longest > width {
		t.Errorf("longest rendered line is %d columns, want <= %d", longest, width)
	}
	// Wrapping must not cost any words.
	flat := strings.Join(strings.Fields(out), " ")
	if !strings.Contains(flat, "expires them after thirty minutes.") {
		t.Errorf("tail of the paragraph went missing; got %q", flat)
	}
}

// A reply after tool work starts after a blank row, so a tool's last output
// line doesn't read as part of the answer.
func TestReplyAfterToolsIsSetApart(t *testing.T) {
	out := ansi.Strip(testRenderer().RenderThread([]ThreadEntry{
		ToolEntry{Name: "bash", Detail: "ls", Done: true, Output: "a"},
		AssistantEntry{Content: "Done."},
	}, nil))
	if !strings.Contains(out, "⎿  a\n\n") {
		t.Errorf("no blank row between the output and the reply:\n%s", out)
	}
}

// Your message wraps to the thread on a band the thread's width, and blank
// rows set it apart from the turn around it.
func TestUserMessageWrapsOnABand(t *testing.T) {
	r := testRenderer()
	r.width = 20
	long := "please list every go file in internal and say what it does"
	lines := strings.Split(UserEntry{Content: long}.render(r), "\n")
	if len(lines) < 3 {
		t.Fatalf("message did not wrap: %q", lines)
	}
	var words []string
	for i, l := range lines {
		if w := lipgloss.Width(l); w != 22 {
			t.Errorf("band row %d is %d wide, want 22", i, w)
		}
		words = append(words, strings.Fields(strings.TrimPrefix(ansi.Strip(l), "› "))...)
	}
	if strings.Join(words, " ") != long {
		t.Errorf("wrapped text = %q", strings.Join(words, " "))
	}
	// The text after the mark is still on the band: no reset since the last
	// background was set.
	first := lines[0]
	before, _, found := strings.Cut(first, "please")
	if !found {
		t.Fatalf("first row has no text: %q", first)
	}
	if bg := strings.LastIndex(before, "48;"); bg < 0 || strings.LastIndex(before, "\x1b[0m") > bg || strings.LastIndex(before, "\x1b[m") > bg {
		t.Errorf("first row's text is off the band: %q", first)
	}
	out := ansi.Strip(r.RenderThread([]ThreadEntry{
		AssistantEntry{Content: "hi"}, UserEntry{Content: "x"}, AssistantEntry{Content: "y"},
	}, nil))
	if !strings.Contains(out, "\n\n› x") || !strings.Contains(out, "x"+strings.Repeat(" ", 19)+"\n\n") {
		t.Errorf("no blank rows around the message:\n%q", out)
	}
}

// Esc mid-tool leaves no row spinning: the open call reads as stopped.
func TestInterruptStopsOpenToolRows(t *testing.T) {
	m := applyAll(newEventTestModel(t),
		agent.ToolStart{ID: "1", Name: "bash", Detail: "sleep 9"},
	)
	m.state = stateThinking
	m.interruptActiveTurn()
	for _, e := range m.thread {
		if e, ok := e.(ToolEntry); ok && (!e.Done || !e.Stopped) {
			t.Errorf("row after Esc = %+v, want done and stopped", e)
		}
	}
}

// Paths inside the project read relative to it; a shell command is shown
// as it ran.
func TestToolPathsReadRelativeToTheProject(t *testing.T) {
	m := newEventTestModel(t)
	m.dir.full = "/work/proj"
	m = applyAll(m,
		agent.ToolStart{ID: "1", Name: "read", Detail: "/work/proj/a/b.go"},
		agent.ToolStart{ID: "2", Name: "bash", Detail: "cat /work/proj/a/b.go"},
	)
	var got []string
	for _, e := range m.thread {
		if e, ok := e.(ToolEntry); ok {
			got = append(got, e.Detail)
		}
	}
	if strings.Join(got, "|") != "a/b.go|cat /work/proj/a/b.go" {
		t.Errorf("details = %q", got)
	}
}

// Nothing in the thread is wider than the box (the renderer's width plus
// the gutter): the viewport has no sideways
// scrolling, so anything past the edge would be lost.
func TestEveryRowFitsTheWidth(t *testing.T) {
	const width = 40
	long := "echo first part of a deliberately long command line; echo second part that keeps going past the edge"
	r := newRenderer(true, theme.Get("nord"), width-threadGutter)
	out := r.RenderThread([]ThreadEntry{
		UserEntry{Content: long},
		ToolEntry{Name: "bash", Detail: long, Done: true, Output: strings.Repeat("x", 150)},
		ToolEntry{Name: "read", Detail: long, Done: true, IsError: true, Output: "error: " + long},
		CommandEntry{Content: long},
		ErrorEntry{Content: long},
		SystemEntry{Content: long},
		AssistantEntry{Content: "Run:\n\n```sh\n" + long + "\n```"},
	}, nil)
	for i, row := range strings.Split(out, "\n") {
		if w := lipgloss.Width(row); w > width {
			t.Errorf("row %d is %d wide, past %d: %q", i, w, width, ansi.Strip(row))
		}
	}
}

// A long command wraps under the tool's name and stops after two rows.
func TestLongCommandStopsAfterTwoRows(t *testing.T) {
	r := newRenderer(true, theme.Get("nord"), 40-threadGutter)
	long := "echo first part of a deliberately long command line; echo second part that keeps going past the edge"
	rows := strings.Split(ansi.Strip(ToolEntry{Name: "bash", Detail: long}.render(r)), "\n")
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2: %q", len(rows), rows)
	}
	if !strings.HasPrefix(rows[0], "⏺ Bash(echo first") || !strings.HasPrefix(rows[1], "  ") || !strings.HasSuffix(rows[1], "…)") {
		t.Errorf("rows = %q, want the call wrapped under its name and ending in …)", rows)
	}

	short := ansi.Strip(ToolEntry{Name: "bash", Detail: "ls"}.render(r))
	if short != "⏺ Bash(ls)" {
		t.Errorf("short call = %q", short)
	}
}

// Output rows count toward the three-row cap after wrapping, so the hidden
// count says how many rows are left, not source lines.
func TestWrappedOutputCountsTowardTheCap(t *testing.T) {
	r := newRenderer(true, theme.Get("nord"), 40-threadGutter)
	// 35 columns of room after the five-column indent: 150 x's is 5 rows.
	out := ansi.Strip(ToolEntry{Name: "bash", Detail: "x", Done: true, Output: strings.Repeat("x", 150)}.render(r))
	rows := strings.Split(out, "\n")
	if len(rows) != 5 || strings.TrimSpace(rows[4]) != "… +2 lines" {
		t.Errorf("rows = %q, want the call, 3 output rows and … +2 lines", rows)
	}
}

// A proposed command sits apart from the reply above it, as it does after
// tool calls.
func TestBlankRowBeforeAProposedCommand(t *testing.T) {
	out := ansi.Strip(testRenderer().RenderThread([]ThreadEntry{
		AssistantEntry{Content: "Here's a command to run the tests:"},
		CommandEntry{Content: "go test ./..."},
	}, nil))
	if !strings.Contains(out, "tests:\n\n  $ go test ./...") {
		t.Errorf("no blank row between the reply and its command:\n%q", out)
	}
}
