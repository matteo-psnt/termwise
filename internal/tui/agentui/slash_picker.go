package agentui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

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
	cursor   int    // index into visible()
	current  string // the option Value matching today's setting

	// filterable lets typing narrow the list.
	filterable bool
	filter     string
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
	p.cursor = p.indexOf(current)
	return p
}

// indexOf returns the visible row holding value, or 0.
func (p slashPicker) indexOf(value string) int {
	for i, opt := range p.visible() {
		if opt.Value == value {
			return i
		}
	}
	return 0
}

// visible is the rows on screen now: the full list when it is open, the
// options narrowed by the filter, and the "more" row when there is one.
func (p slashPicker) visible() []slashOption {
	src := p.options
	if p.moreOpen {
		src = p.more
	}
	var out []slashOption
	for _, opt := range src {
		if p.filter == "" || strings.Contains(strings.ToLower(opt.Label+" "+opt.Value), strings.ToLower(p.filter)) {
			out = append(out, opt)
		}
	}
	if p.more != nil && !p.moreOpen {
		out = append(out, slashOption{Label: moreLabel})
	}
	return out
}

// focused returns the Value under the cursor, or "" for none or the "more"
// row.
func (p slashPicker) focused() string {
	rows := p.visible()
	if p.cursor < 0 || p.cursor >= len(rows) {
		return ""
	}
	return rows[p.cursor].Value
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
	rows := p.visible()
	n := len(rows)
	k := msg.String()
	switch {
	case k == "up" || k == "ctrl+p" || (p.slider && k == "left"):
		p.cursor = max(p.cursor-1, 0)
	case k == "down" || k == "ctrl+n" || (p.slider && k == "right"):
		p.cursor = min(p.cursor+1, max(n-1, 0))
	case k == "esc":
		if p.moreOpen {
			p.moreOpen = false
			p.filter = ""
			p.cursor = len(p.visible()) - 1
			return p, pickResult{}
		}
		return p, pickResult{cancelled: true}
	case k == "enter":
		return p.choose(p.cursor, false)
	case k == "s" && p.session:
		return p.choose(p.cursor, true)
	case k == "backspace" && p.filterable:
		if p.filter != "" {
			r := []rune(p.filter)
			p.filter = string(r[:len(r)-1])
			p.cursor = p.indexOf(p.current)
		}
	case p.filterable && msg.Text != "" && (msg.Mod == 0 || msg.Mod == tea.ModShift):
		p.typeFilter(msg.Text)
	default:
		if d, ok := p.digitRow(k, n); ok {
			if p.slider {
				p.cursor = d - 1
				return p, pickResult{}
			}
			return p.choose(d-1, false)
		}
	}
	return p, pickResult{}
}

// typeFilter adds text to the filter and moves to its first match.
func (p *slashPicker) typeFilter(text string) {
	p.filter += text
	p.cursor = 0
}

// digitRow reads k as a row number 1–9 among n rows, if that row is on
// screen.
func (p slashPicker) digitRow(k string, n int) (int, bool) {
	d, err := strconv.Atoi(k)
	from, to := look.Window(p.cursor, n, pickerRows)
	return d, err == nil && d >= 1 && d <= min(n, 9) && d-1 >= from && d-1 < to
}

// choose acts on row i: opens the full list for the "more" row, otherwise
// returns its value.
func (p slashPicker) choose(i int, session bool) (slashPicker, pickResult) {
	rows := p.visible()
	if i < 0 || i >= len(rows) {
		return p, pickResult{}
	}
	if p.more != nil && !p.moreOpen && i == len(rows)-1 {
		p.moreOpen = true
		p.filter = ""
		p.cursor = p.indexOf(p.current)
		return p, pickResult{}
	}
	return p, pickResult{value: rows[i].Value, submitted: !session, session: session}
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
	rows := p.visible()
	if p.slider {
		labels := make([]string, len(rows))
		for i, o := range rows {
			labels[i] = o.Label
		}
		panel.Body = s.Slider(labels, p.cursor)
	} else {
		if p.filter != "" {
			panel.Body = append(panel.Body, s.Faint.Render("Filter: ")+s.Input(p.filter, "", true), "")
		}
		if len(rows) == 0 {
			panel.Body = append(panel.Body, s.Faint.Render("Nothing matches."))
		}
		from, to := look.Window(p.cursor, len(rows), pickerRows)
		items := make([]look.Item, 0, to-from)
		for _, o := range rows[from:to] {
			items = append(items, look.Item{Title: o.Label, Desc: o.Detail, Badge: o.Badge, Swatch: o.Swatch, Current: o.Value != "" && o.Value == p.current})
		}
		panel.Body = append(panel.Body, s.List(items, p.cursor-from, from, len(rows))...)
	}
	if p.session {
		panel.Hints = []string{"enter", "use as default", "s", "use for this session"}
	}
	if p.filterable && p.filter == "" {
		panel.Hints = append(panel.Hints, "type", "filter")
	}
	return s.Panel(panel, w)
}

// openSlashPicker activates the slash-picker sub-TUI for the given command.
func (m Model) openSlashPicker(p slashPicker) (tea.Model, tea.Cmd) {
	m.slashPicker = &p
	m.state = stateSlashPicker
	return m, nil
}
