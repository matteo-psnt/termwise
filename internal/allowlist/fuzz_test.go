package allowlist

import (
	"strings"
	"testing"
)

var fuzzSeeds = []string{
	`ls -la`, `cat go.mod`, `git status`, `git log --oneline -5`, `rg -n "x" .`,
	`find . -name '*.go'`, `echo hi | wc -l`, `PAGER=cat git log`, `sort -uo out.txt in.txt`,
	`xargs cat`, `go env GOPATH`, `ls; rm -rf /`, `cat $(echo x)`, "ls\nrm x", `a && b || c`,
	`git --no-pager diff`, `printf '%s' "$HOME"`, `env`, `ls > /tmp/x`, `cat <<EOF`,
	`find . \-delete`, `sort {-o,out} in`, `rg x *`, `find . -exec cat {} \;`, `xargs -l cat`,
}

// The rules must answer any input without panicking, and the two entry points
// must agree: a command has a reason exactly when it needs approval.
func FuzzApprovalIsConsistent(f *testing.F) {
	for _, s := range fuzzSeeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, cmd string) {
		needs := NeedsApproval(cmd)
		reason := ApprovalReason(cmd)
		if needs != (reason != "") {
			t.Fatalf("NeedsApproval(%q) = %v but ApprovalReason = %q", cmd, needs, reason)
		}
	})
}

// Whatever runs unasked, chaining a write or a deletion onto it must not.
// This is the property every allowlist bypass breaks.
func FuzzApprovedCommandCannotCarryAWrite(f *testing.F) {
	for _, s := range fuzzSeeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, cmd string) {
		if NeedsApproval(cmd) || strings.ContainsAny(cmd, "#'\"`") {
			// Quotes and comments can swallow the suffix as text.
			return
		}
		for _, tail := range []string{
			" ; rm -rf ./important",
			" && touch ./owned",
			" > ./owned",
			" | sh",
		} {
			if !NeedsApproval(cmd + tail) {
				t.Errorf("NeedsApproval(%q) = false", cmd+tail)
			}
		}
	})
}
