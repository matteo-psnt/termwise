package agentui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/tui/list"
	"github.com/matteo-psnt/termwise/internal/tui/look"
)

// slashOption is one row in a slashPicker. Label is the primary text shown
// to the user; Detail is an optional dimmed second line (e.g. a provider or
// a setting's value); Value is the canonical string returned when the row is
// selected and passed to the command's Run handler.
type slashOption struct {
	Label  string
	Detail string
	Badge  string // short dimmed note after the label
	Swatch string // drawn as given after the label
	Value  string
}

// simpleOptions builds slashOptions where Label == Value and Detail is empty.
func simpleOptions(values []string) []slashOption {
	out := make([]slashOption, len(values))
	for i, v := range values {
		out[i] = slashOption{Label: v, Value: v}
	}
	return out
}

// pickerRows is how many rows a long list shows at once.
const pickerRows = 10

// slashPicker is the list picker used by /theme, /effort, /model and the
// /config editor. It renders in the input row while stateSlashPicker or
// stateConfigEditor is active.
type slashPicker struct {
	cmd      string // command name including the leading slash, e.g. "/effort"
	title    string
	subtitle string
	options  []slashOption
	list     list.List
	current  string // the option Value matching today's setting

	// session offers s to apply the choice to this session only.
	session bool
	// slider draws the options as a row moved with ←/→, for /effort.
	slider bool
	// more, when set, is the full list behind a "Choose another model…" row
	// at the end of options; choosing that row swaps it in, esc swaps back.
	more     []slashOption
	moreOpen bool
}

// moreLabel is the row that opens the full list.
const moreLabel = "Choose another model…"

func newSlashPicker(cmd, title, subtitle string, options []slashOption, current string) slashPicker {
	p := slashPicker{cmd: cmd, title: title, subtitle: subtitle, options: options, current: current}
	p.list = p.listAt(current)
	return p
}

// listAt is a fresh list with its cursor on value, or on the first row.
func (p slashPicker) listAt(value string) list.List {
	at := slices.IndexFunc(p.rows(), func(o slashOption) bool { return o.Value == value })
	return list.List{At: max(at, 0), Height: pickerRows}
}

// rows is what there is to pick from now: the full list when it is open, or
// the options and the "more" row when there is one.
func (p slashPicker) rows() []slashOption {
	if p.moreOpen {
		return p.more
	}
	if p.more != nil {
		return append(slices.Clone(p.options), slashOption{Label: moreLabel})
	}
	return p.options
}

// rowTexts is what each row is filtered by.
func (p slashPicker) rowTexts() []string {
	rows := p.rows()
	out := make([]string, len(rows))
	for i, o := range rows {
		out[i] = o.Label + " " + o.Value
	}
	return out
}

// focused returns the Value under the cursor, or "" for none or the "more"
// row.
func (p slashPicker) focused() string {
	if i, ok := p.list.Selected(p.rowTexts()); ok {
		return p.rows()[i].Value
	}
	return ""
}

// pickResult is what a key did to the picker.
type pickResult struct {
	value     string
	submitted bool // enter: apply and save
	session   bool // s: apply to this session only
	cancelled bool
}

// Update applies a key.
func (p slashPicker) Update(msg tea.KeyPressMsg) (slashPicker, pickResult) {
	key := msg.String()
	if p.slider {
		if d := list.StepAcross(key); d != 0 {
			p.list.At = min(max(p.list.At+d, 0), len(p.options)-1)
			return p, pickResult{}
		}
	}
	if key == "s" && p.session && !p.list.Filtering() {
		return p.choose(true)
	}
	switch p.list.Key(msg, p.rowTexts()) {
	case list.Back:
		if !p.moreOpen {
			return p, pickResult{cancelled: true}
		}
		p.moreOpen = false
		p.list = list.List{At: len(p.options), Height: pickerRows}
	case list.Choose:
		// On the slider a digit only moves.
		if !p.slider || key == "enter" {
			return p.choose(false)
		}
	}
	return p, pickResult{}
}

// choose takes the row under the cursor: it opens the full list for the "more"
// row, otherwise it returns the row's value.
func (p slashPicker) choose(session bool) (slashPicker, pickResult) {
	value := p.focused()
	if p.more != nil && !p.moreOpen && p.list.At == len(p.options) {
		p.moreOpen = true
		p.list = p.listAt(p.current)
		return p, pickResult{}
	}
	return p, pickResult{value: value, submitted: !session, session: session}
}

// View renders the picker in the input row.
func (p slashPicker) View(r Renderer) string {
	s := r.look
	w := r.width
	if w <= 0 {
		w = 80
	}
	title := p.title
	if p.moreOpen {
		title = "All models"
	}
	panel := look.Panel{Title: title, Sub: p.subtitle}
	rows, texts := p.rows(), p.rowTexts()
	if p.slider {
		labels := make([]string, len(rows))
		for i, o := range rows {
			labels[i] = o.Label
		}
		panel.Body = s.Slider(labels, p.list.At)
	} else {
		panel.Body = p.list.View(s, texts, func(i int) look.Item {
			o := rows[i]
			return look.Item{Title: o.Label, Desc: o.Detail, Badge: o.Badge, Swatch: o.Swatch, Current: o.Value != "" && o.Value == p.current}
		})
	}
	if p.session {
		panel.Hints = []string{"enter", "use as default"}
		if !p.list.Filtering() {
			panel.Hints = append(panel.Hints, "s", "use for this session")
		}
	}
	panel.Hints = append(panel.Hints, p.list.Hints(texts)...)
	return s.Panel(panel, w)
}

// openSlashPicker activates the slash-picker sub-TUI for the given command.
func (m Model) openSlashPicker(p slashPicker) (tea.Model, tea.Cmd) {
	m.slashPicker = &p
	m.state = stateSlashPicker
	return m, nil
}
