package tty

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// Whatever goes in, nothing that can act on a terminal comes out, the result
// is stable, and readable text is untouched.
func FuzzVisibleControls(f *testing.F) {
	for _, s := range []string{"plain", "a\x1b[2Jb", "\x1b]52;c;ZXZpbA==\x07", "crlf\r\nline", "\x9b31m", "tab\tnl\n", "\x00\x7f"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		out := VisibleControls(s)
		if strings.ContainsFunc(out, isHiddenControl) {
			t.Fatalf("VisibleControls(%q) = %q still has a control character", s, out)
		}
		if again := VisibleControls(out); again != out {
			t.Fatalf("not stable: %q then %q", out, again)
		}
		if !strings.ContainsFunc(s, isHiddenControl) && out != s {
			t.Fatalf("changed text with no controls: %q -> %q", s, out)
		}
		if utf8.ValidString(s) && !utf8.ValidString(out) {
			t.Fatalf("made valid UTF-8 invalid: %q -> %q", s, out)
		}
	})
}
