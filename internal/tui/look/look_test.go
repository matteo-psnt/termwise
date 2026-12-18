package look

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/matteo-psnt/termwise/internal/theme"
)

func plain(lines []string) string { return ansi.Strip(strings.Join(lines, "\n")) }

func TestListNumbersMarksAndScroll(t *testing.T) {
	s := New(true, theme.Get(theme.DefaultName))
	got := plain(s.List([]Item{
		{Title: "Haiku", Desc: "Anthropic", Current: true},
		{Title: "Skip", Key: "esc"},
	}, 1, 3, 9))
	want := strings.Join([]string{
		"  ↑ 3 more",
		"  4. Haiku (current)",
		"     Anthropic",
		"› 5. Skip (esc)",
		"  ↓ 4 more",
	}, "\n")
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestPanelLeavesOutEmptyParts(t *testing.T) {
	s := New(true, theme.Get(theme.DefaultName))
	got := ansi.Strip(s.Panel(Panel{Title: "Theme", Body: []string{"row"}}, 80))
	if got != "  Theme\n\n  row" {
		t.Errorf("got %q", got)
	}
}

func TestSliderUnderlinesSelected(t *testing.T) {
	s := New(true, theme.Get(theme.DefaultName))
	got := plain(s.Slider([]string{"low", "medium"}, 1))
	want := "faster   low   medium   smarter\n               ▔▔▔▔▔▔"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestWindowKeepsPosVisible(t *testing.T) {
	for _, c := range []struct{ pos, n, h, from, to int }{
		{0, 3, 5, 0, 3}, {0, 20, 5, 0, 5}, {10, 20, 5, 8, 13}, {19, 20, 5, 15, 20},
	} {
		if f, to := Window(c.pos, c.n, c.h); f != c.from || to != c.to {
			t.Errorf("Window(%d,%d,%d) = %d,%d want %d,%d", c.pos, c.n, c.h, f, to, c.from, c.to)
		}
	}
}

// Every theme shows four different colours, light and dark.
func TestSwatchesShowFourDifferentColours(t *testing.T) {
	for _, dark := range []bool{true, false} {
		s := New(dark, theme.Get(theme.DefaultName))
		for _, p := range theme.All() {
			got := s.Swatches(p)
			dots := strings.Split(got, " ")
			seen := map[string]bool{}
			for _, d := range dots {
				seen[d] = true
			}
			if len(dots) != 4 || len(seen) != 4 {
				t.Errorf("%s dark=%v: %q", p.Name, dark, got)
			}
		}
	}
}
