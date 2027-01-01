package agentui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/tui/look"
)

// picker is the sub-model for the ask tool UI: the agent's options, a row to
// type your own answer, and Skip. The question itself is in the thread just
// above.
type picker struct {
	question    string
	options     []string
	multiSelect bool

	cursor    int
	selected  map[int]bool
	otherText string
}

func newPicker(question string, options []string, multiSelect bool) picker {
	return picker{
		question:    question,
		options:     options,
		multiSelect: multiSelect,
		selected:    make(map[int]bool),
	}
}

// skipAnswer is what the agent gets when the user skips or presses esc.
const skipAnswer = "User cancelled"

// totalItems is the number of rows: the options, "type your own", Skip.
func (p picker) totalItems() int { return len(p.options) + 2 }

// onOther reports whether the cursor is on the row you type into.
func (p picker) onOther() bool { return p.cursor == len(p.options) }

func (p picker) onSkip() bool { return p.cursor == len(p.options)+1 }

// Update handles keyboard input for the picker.
// Returns (updatedPicker, result, submitted, cancelled).
func (p picker) Update(msg tea.KeyPressMsg) (picker, string, bool, bool) {
	switch msg.Code {
	case tea.KeyUp:
		p.cursor = max(p.cursor-1, 0)
		return p, "", false, false
	case tea.KeyDown:
		p.cursor = min(p.cursor+1, p.totalItems()-1)
		return p, "", false, false
	case tea.KeyEscape:
		return p, skipAnswer, false, true
	case tea.KeyEnter:
		return p.enter()
	case tea.KeyBackspace:
		// Trim a rune, not a byte — byte slicing corrupts multi-byte input.
		if p.onOther() && p.otherText != "" {
			r := []rune(p.otherText)
			p.otherText = string(r[:len(r)-1])
		}
		return p, "", false, false
	case tea.KeySpace:
		// On the type-your-own row space is ordinary text: free-text answers
		// are usually more than one word.
		switch {
		case p.onOther():
			p.otherText += " "
		case p.multiSelect && !p.onSkip():
			p.selected[p.cursor] = !p.selected[p.cursor]
		}
		return p, "", false, false
	}
	if msg.Text == "" {
		return p, "", false, false
	}
	// A number picks (or, picking several, toggles) that option.
	if n, err := strconv.Atoi(msg.Text); err == nil && !p.onOther() && n >= 1 && n <= len(p.options) {
		if p.multiSelect {
			p.selected[n-1] = !p.selected[n-1]
			return p, "", false, false
		}
		return p, p.options[n-1], true, false
	}
	p.typeAnswer(msg.Text)
	return p, "", false, false
}

// typeAnswer adds text to your own answer, moving to its row from any other.
func (p *picker) typeAnswer(text string) {
	p.cursor = len(p.options)
	p.otherText += text
}

func (p picker) enter() (picker, string, bool, bool) {
	switch {
	case p.onSkip():
		return p, skipAnswer, false, true
	case p.onOther():
		if p.otherText == "" {
			return p, "", false, false
		}
		return p, p.otherText, true, false
	case !p.multiSelect:
		return p, p.options[p.cursor], true, false
	}
	var results []string
	for i, opt := range p.options {
		if p.selected[i] {
			results = append(results, opt)
		}
	}
	if len(results) == 0 {
		// Nothing toggled — use the option under the cursor.
		results = []string{p.options[p.cursor]}
	}
	return p, strings.Join(results, ", "), true, false
}

// View renders the picker list.
func (p picker) View(r Renderer) string {
	s := r.look
	items := make([]look.Item, 0, p.totalItems())
	for i, opt := range p.options {
		items = append(items, look.Item{Title: opt, Check: p.multiSelect, Checked: p.selected[i]})
	}
	items = append(items,
		look.Item{Input: s.Input(p.otherText, "Type your own answer", p.onOther())},
		look.Item{Title: "Skip", Key: "esc"})
	var hints []string
	if p.multiSelect {
		hints = []string{"space", "select", "enter", "confirm"}
	}
	w := r.width
	if w <= 0 {
		w = 80
	}
	return s.Panel(look.Panel{Body: s.List(items, p.cursor, 0, len(items)), Hints: hints}, w)
}
