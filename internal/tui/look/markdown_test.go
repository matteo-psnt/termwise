package look

import (
	"strings"
	"testing"

	"github.com/matteo-psnt/termwise/internal/theme"
)

const sample = "# Title\n\nSee `ls` and [docs](https://example.com).\n\n```go\nfunc main() { return 42 }\n```\n"

func render(t *testing.T, dark bool, name string) string {
	t.Helper()
	gr, err := NewMarkdown(dark, theme.Get(name), 80)
	if err != nil {
		t.Fatal(err)
	}
	out, err := gr.Render(sample)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Code takes the theme's own colours, and switching theme switches them:
// glamour on its own registers one code style for the whole process.
func TestCodeTakesEachThemesColours(t *testing.T) {
	// Catppuccin Mocha's keyword (mauve #cba6f7) and Latte's (#8839ef).
	if out := render(t, true, "catppuccin"); !strings.Contains(out, "38;2;203;166;247") {
		t.Errorf("mocha keyword colour missing:\n%q", out)
	}
	if out := render(t, false, "catppuccin"); !strings.Contains(out, "38;2;136;57;239") {
		t.Errorf("latte keyword colour missing:\n%q", out)
	}
	// Gruvbox dark's keyword is bright red #fb4934.
	if out := render(t, true, "gruvbox"); !strings.Contains(out, "38;2;251;73;52") {
		t.Errorf("gruvbox keyword colour missing:\n%q", out)
	}
}

// The terminal theme stays on the terminal's 16 colours: keywords are
// magenta (35), with no 24-bit colour anywhere in the code.
func TestTerminalThemeUsesANSIColours(t *testing.T) {
	out := render(t, true, theme.DefaultName)
	if !strings.Contains(out, "\x1b[35m") {
		t.Errorf("want ANSI magenta keywords:\n%q", out)
	}
	_, code, ok := strings.Cut(out, "func")
	if !ok || strings.Contains(code, "38;2;") {
		t.Errorf("terminal theme code uses 24-bit colour:\n%q", code)
	}
}
