package agent

import (
	"context"
	"testing"

	"github.com/matteo-psnt/termwise/internal/agent/agenttest"
)

// Models dress up one-word answers. Punctuation and emphasis around "safe"
// still mean safe; anything more than the bare word does not.
func TestJudgeReadsTheVerdictThroughPunctuationAndEmphasis(t *testing.T) {
	for reply, want := range map[string]bool{
		"safe":           true,
		"Safe.":          true,
		"SAFE":           true,
		"**safe**":       true,
		"`safe`":         true,
		"  safe!\n":      true,
		"unsafe":         false,
		"Unsafe.":        false,
		"safe, but":      false,
		"not safe":       false,
		"safe unsafe":    false,
		"":               false,
		"**unsafe**":     false,
		"probably safe.": false,
	} {
		got, err := Judge(context.Background(), agenttest.New(agenttest.Step{Text: reply}), "ls")
		if err != nil {
			t.Fatalf("Judge(%q): %v", reply, err)
		}
		if got != want {
			t.Errorf("Judge reply %q = %v, want %v", reply, got, want)
		}
	}
}
