package agentui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// linkLine renders a reply the way the thread does, hyperlink escapes
// included, and returns its first line.
func linkLine(t *testing.T, markdown string) string {
	t.Helper()
	for l := range strings.Lines(testRenderer().RenderThread([]ThreadEntry{AssistantEntry{Content: markdown}}, nil)) {
		if strings.Contains(l, "\x1b]8;") {
			return strings.TrimRight(l, "\n")
		}
	}
	t.Fatal("no hyperlink in the rendered reply")
	return ""
}

func TestFindLinksInARenderedReply(t *testing.T) {
	for _, md := range []string{
		"See [the docs](https://example.com/a?b=1).",
		"See https://example.com/a?b=1.",
		"Is it https://example.com/a?b=1?!",
	} {
		line := linkLine(t, md)
		links := findLinks(line)
		if len(links) != 1 {
			t.Fatalf("%q: links = %+v, want one", md, links)
		}
		l := links[0]
		if l.URL != "https://example.com/a?b=1" {
			t.Errorf("%q: URL = %q", md, l.URL)
		}
		if got := ansi.Strip(ansi.Cut(line, l.StartX, l.EndX)); got != l.URL {
			t.Errorf("%q: clickable text = %q, want the URL", md, got)
		}
	}
}

func TestSelectionAcrossALink(t *testing.T) {
	line := linkLine(t, "See [the docs](https://example.com/a) today")
	plain := ansi.Strip(line)
	from := strings.Index(plain, "docs")
	to := strings.Index(plain, "today")
	sel := selectionState{startCol: from, endCol: to + len("today")}
	if got := extractSelection(line, sel); got != "docs https://example.com/a today" {
		t.Errorf("copied %q", got)
	}
	if got := highlighted(applySelectionToView(line, sel)); got != "docs https://example.com/a today" {
		t.Errorf("highlighted %q", got)
	}
	if got := ansi.Strip(applySelectionToView(line, sel)); got != plain {
		t.Errorf("highlighting changed the text to %q", got)
	}
}

// Wide characters take two columns, and one emoji can be several runes.
func TestSelectionCountsWideCharacters(t *testing.T) {
	line := "a👨‍👩‍👧b日本c"
	sel := selectionState{startCol: 3, endCol: 8}
	if got := extractSelection(line, sel); got != "b日本" {
		t.Errorf("copied %q", got)
	}
	for start := range 9 {
		for end := start + 1; end <= 9; end++ {
			if got := ansi.Strip(applyInverse(line, start, end)); got != line {
				t.Errorf("highlighting %d-%d changed the text to %q", start, end, got)
			}
		}
	}
}

// highlighted is the text of s drawn in inverse video.
func highlighted(s string) string {
	var b strings.Builder
	var state byte
	on := false
	for s != "" {
		seq, width, n, next := ansi.DecodeSequence(s, state, nil)
		s, state = s[n:], next
		switch {
		case seq == "\x1b[7m":
			on = true
		case seq == "\x1b[27m", seq == "\x1b[m", seq == "\x1b[0m":
			on = false
		case width > 0 && on:
			b.WriteString(seq)
		}
	}
	return b.String()
}

// The highlight must be put back after a colour reset inside the selection.
func TestSelectionHighlightSurvivesAReset(t *testing.T) {
	if got := highlighted(applyInverse("a\x1b[31mb\x1b[0mcd", 1, 3)); got != "bc" {
		t.Errorf("highlighted %q, want bc", got)
	}
}
