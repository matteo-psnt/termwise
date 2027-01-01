package list

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/matteo-psnt/termwise/internal/theme"
	"github.com/matteo-psnt/termwise/internal/tui/look"
)

func keyMsg(k string) tea.KeyPressMsg {
	switch k {
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	}
	return tea.KeyPressMsg{Code: rune(k[0]), Text: k}
}

// press sends keys, separated by spaces, and returns the last one's action.
func press(l *List, rows []string, keys string) Action {
	act := None
	for _, k := range strings.Fields(keys) {
		act = l.Key(keyMsg(k), rows)
	}
	return act
}

func numbers(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("row %d", i+1)
	}
	return out
}

func TestKeys(t *testing.T) {
	fruit := []string{"apple", "banana", "cherry", "date", "elder", "fig", "grape", "jujube", "kiwi", "lemon", "mango"}
	for _, tt := range []struct {
		name, keys string
		rows       []string
		at         int
		act        Action
		filtering  bool
	}{
		{name: "down and up", rows: numbers(3), keys: "down down up", at: 1},
		{name: "j and k", rows: numbers(3), keys: "j j k", at: 1},
		{name: "stops at the ends", rows: numbers(3), keys: "k j j j j", at: 2},
		{name: "enter chooses", rows: numbers(3), keys: "j enter", at: 1, act: Choose},
		{name: "a digit chooses", rows: numbers(3), keys: "3", at: 2, act: Choose},
		{name: "a digit past the end does nothing", rows: numbers(3), keys: "4"},
		{name: "esc goes back", rows: numbers(3), keys: "esc", act: Back},
		{name: "b is not a key", rows: numbers(3), keys: "j b", at: 1},
		{name: "nothing to choose", keys: "j enter"},
		{name: "a short list has no filter", rows: numbers(9), keys: "/ j", at: 1},
		{name: "filter", rows: fruit, keys: "/ k i", at: 8, filtering: true},
		{name: "j and k are text in the filter", rows: fruit, keys: "/ j", at: 7, filtering: true},
		{name: "arrows move among the matches", rows: fruit, keys: "/ a n down", at: 10, filtering: true},
		{name: "enter chooses a match", rows: fruit, keys: "/ k i enter", at: 8, act: Choose, filtering: true},
		{name: "enter with no match does nothing", rows: fruit, keys: "/ z z enter", filtering: true},
		{name: "esc leaves the filter on the same row", rows: fruit, keys: "/ k i esc", at: 8},
		{name: "a second esc goes back", rows: fruit, keys: "/ k i esc esc", at: 8, act: Back},
		{name: "backspace widens", rows: fruit, keys: "/ k i z backspace", at: 8, filtering: true},
		{name: "backspace on nothing leaves", rows: fruit, keys: "/ backspace j", at: 1},
	} {
		l := List{Height: 5}
		act := press(&l, tt.rows, tt.keys)
		if l.At != tt.at || act != tt.act || l.Filtering() != tt.filtering {
			t.Errorf("%s: at %d, action %d, filtering %v; want %d, %d, %v", tt.name, l.At, act, l.Filtering(), tt.at, tt.act, tt.filtering)
		}
	}
}

// Digits only pick rows on screen: once row 1 has scrolled away, 1 does not
// pick it.
func TestDigitsOnlyPickRowsOnScreen(t *testing.T) {
	l := List{At: 15, Height: 5}
	if act := press(&l, numbers(30), "1"); act != None || l.At != 15 {
		t.Errorf("1 = action %d at row %d while row 1 was off screen", act, l.At)
	}
}

func TestViewShowsTheFilterAndItsMatches(t *testing.T) {
	rows := numbers(12)
	l := List{Height: 5}
	draw := func() string {
		s := look.New(true, theme.Get(theme.DefaultName))
		return ansi.Strip(strings.Join(l.View(s, rows, func(i int) look.Item { return look.Item{Title: rows[i]} }), "\n"))
	}
	if got := draw(); strings.Contains(got, "Filter") || !strings.Contains(got, "› 1. row 1\n") || !strings.Contains(got, "↓ 7 more") {
		t.Errorf("unfiltered:\n%s", got)
	}
	press(&l, rows, "/ 1 2")
	if got, want := draw(), "Filter: 12▌\n\n› 1. row 12"; got != want {
		t.Errorf("filtered:\n%s\nwant:\n%s", got, want)
	}
	press(&l, rows, "x")
	if got := draw(); !strings.Contains(got, "Nothing matches.") {
		t.Errorf("no match:\n%s", got)
	}
}
