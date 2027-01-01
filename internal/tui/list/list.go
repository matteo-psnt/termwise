// Package list is the list every screen picks from: a cursor, the keys that
// move it and choose, and a filter for long lists. What a row looks like is up
// to the screen.
package list

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/tui/look"
)

// numbered is how many rows a digit can pick. A list with more can be filtered.
const numbered = 9

// List is a cursor over rows, which the caller passes in as the text each is
// filtered by. The zero value starts on the first row and shows them all.
type List struct {
	At     int // the selected row, counted in the whole list
	Height int // how many rows to show at once; 0 for all

	filtering bool
	filter    string
}

// Action is what a key asks of the screen.
type Action int

const (
	None   Action = iota
	Choose        // take the selected row
	Back          // leave the list
)

// Step is how far a key moves the cursor: -1, 1, or 0 for any other key.
func Step(key string) int {
	switch key {
	case "up", "k", "ctrl+p":
		return -1
	case "down", "j", "ctrl+n":
		return 1
	}
	return 0
}

// StepAcross is Step for choices that ← and → also move between.
func StepAcross(key string) int {
	switch key {
	case "left":
		return -1
	case "right":
		return 1
	}
	return Step(key)
}

// Key applies a key. In the filter every character is text.
func (l *List) Key(msg tea.KeyPressMsg, rows []string) Action {
	key := msg.String()
	if l.filtering {
		switch {
		case key == "esc":
			l.filtering, l.filter = false, ""
			return None
		case key == "backspace":
			r := []rune(l.filter)
			if len(r) == 0 {
				l.filtering = false
				return None
			}
			l.setFilter(string(r[:len(r)-1]), rows)
			return None
		case msg.Text != "":
			l.Type(msg.Text, rows)
			return None
		}
	}
	if d := Step(key); d != 0 {
		l.move(d, rows)
		return None
	}
	switch key {
	case "esc":
		return Back
	case "enter":
		if _, ok := l.Selected(rows); ok {
			return Choose
		}
	case "/":
		l.filtering = len(rows) > numbered
	default:
		if l.pickNumber(key, rows) {
			return Choose
		}
	}
	return None
}

// Filtering reports whether keys are going into the filter.
func (l List) Filtering() bool { return l.filtering }

// Type adds text to the filter and moves to its first match.
func (l *List) Type(text string, rows []string) { l.setFilter(l.filter+text, rows) }

func (l *List) setFilter(filter string, rows []string) {
	l.filter = filter
	if m := l.matches(rows); len(m) > 0 {
		l.At = m[0]
	}
}

// Selected is the row under the cursor, if the filter leaves one.
func (l List) Selected(rows []string) (int, bool) {
	return l.At, slices.Contains(l.matches(rows), l.At)
}

// matches is the rows the filter leaves, in order.
func (l List) matches(rows []string) []int {
	var out []int
	for i, r := range rows {
		if strings.Contains(strings.ToLower(r), strings.ToLower(l.filter)) {
			out = append(out, i)
		}
	}
	return out
}

func (l *List) move(by int, rows []string) {
	m := l.matches(rows)
	if len(m) == 0 {
		return
	}
	l.At = m[min(max(slices.Index(m, l.At)+by, 0), len(m)-1)]
}

// pickNumber moves to the row numbered key, if it is on screen.
func (l *List) pickNumber(key string, rows []string) bool {
	m := l.matches(rows)
	from, to := look.Window(slices.Index(m, l.At), len(m), l.Height)
	n, err := strconv.Atoi(key)
	if err != nil || n < 1 || n > numbered || n-1 < from || n-1 >= to {
		return false
	}
	l.At = m[n-1]
	return true
}

// View draws the rows on screen, each as item describes it, with the filter
// above them when it is open.
func (l List) View(s look.Styles, rows []string, item func(row int) look.Item) []string {
	var out []string
	if l.filtering {
		out = append(out, s.Faint.Render("Filter: ")+s.Input(l.filter, "", true), "")
	}
	m := l.matches(rows)
	if len(m) == 0 {
		return append(out, s.Faint.Render("Nothing matches."))
	}
	at := slices.Index(m, l.At)
	from, to := look.Window(at, len(m), l.Height)
	items := make([]look.Item, 0, to-from)
	for _, row := range m[from:to] {
		items = append(items, item(row))
	}
	return append(out, s.List(items, at-from, from, len(m))...)
}

// Hints is the key to filter with, when the list is long enough to need it.
func (l List) Hints(rows []string) []string {
	if l.filtering || len(rows) <= numbered {
		return nil
	}
	return []string{"/", "filter"}
}
