package agentui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
)

// A proposed or approved command is shown wrapped, never cut: long
// pipelines are the normal case.
func TestCommandLinesWrapAndKeepTheWholeCommand(t *testing.T) {
	m := Model{}
	m.renderer = testRenderer()
	cmd := "find . -type f -exec du -h {} + | sort -hr | head -20 | awk '{print $2}' | xargs wc -l"
	lines := m.commandLines(cmd, 40)
	if len(lines) < 3 {
		t.Errorf("got %d lines; expected the command to wrap", len(lines))
	}
	var plain []string
	for _, l := range lines {
		if w := lipgloss.Width(l); w > 40 {
			t.Errorf("line %q is %d wide, want <= 40", stripANSI(l), w)
		}
		plain = append(plain, strings.TrimPrefix(strings.TrimSpace(stripANSI(l)), "$ "))
	}
	joined := strings.Join(plain, " ")
	for _, token := range strings.Fields(cmd) {
		if !strings.Contains(joined, token) {
			t.Errorf("token %q lost in wrapping\ngot: %s", token, joined)
		}
	}
}

func TestWrapToWidthHardBreaksUnbrokenTokens(t *testing.T) {
	segs := wrapToWidth(strings.Repeat("x", 50), 10)
	if len(segs) < 5 {
		t.Fatalf("got %d segments for a 50-char token at width 10", len(segs))
	}
	for i, s := range segs {
		if lipgloss.Width(s) > 10 {
			t.Errorf("segment %d is %d wide, want <= 10: %q", i, lipgloss.Width(s), s)
		}
	}
}

func TestWrapToWidthLeavesShortLinesAlone(t *testing.T) {
	if got := wrapToWidth("ls -la", 40); len(got) != 1 || got[0] != "ls -la" {
		t.Errorf("wrapToWidth() = %q", got)
	}
}
