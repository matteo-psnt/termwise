package gallery

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/matteo-psnt/termwise/internal/theme"
)

// variant is one design of one UI element. update returns a non-nil outcome
// when the user finishes with it (picks, saves or cancels); the gallery shows
// the outcome and starts the variant over.
type variant interface {
	update(msg tea.Msg) (variant, tea.Cmd, *outcome)
	view(k kit, width, height int) string
}

type outcome struct{ text string }

func done(text string) *outcome { return &outcome{text: text} }

// spec describes a variant for the gallery's header.
type spec struct {
	element string
	title   string
	source  string // the apps the design comes from
	notes   string // what is different about it
	// overlay variants draw as a box over the chat instead of in the
	// input row, which termwise's inline layout doesn't do today.
	overlay bool
	build   func() variant
}

// Model is the gallery program.
type Model struct {
	specs    []spec
	idx      int
	cur      variant
	dark     bool
	themeIdx int
	k        kit
	w, h     int
	toast    string
}

// New returns the gallery with every variant registered.
func New() Model {
	m := Model{specs: allSpecs(), dark: true}
	m.k = newKit(m.dark, m.themeName())
	currentTheme = m.themeName()
	m.cur = m.specs[0].build()
	return m
}

func (m Model) themeName() string { return theme.Names()[m.themeIdx] }

// The smallest terminal every design fits in.
const minW, minH = 100, 32

// currentTheme is the gallery's theme, for the theme variants to start on
// and mark as current. Set before every build.
var currentTheme = theme.DefaultName

// Init asks the terminal for its background so light/dark starts right.
func (Model) Init() tea.Cmd { return tea.RequestBackgroundColor }

// Update routes gallery keys and hands everything else to the variant.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		return m, nil
	case tea.BackgroundColorMsg:
		m.dark = msg.IsDark()
		m.k = newKit(m.dark, m.themeName())
		return m, nil
	case tea.KeyPressMsg:
		if next, cmd, ok := m.galleryKey(msg); ok {
			return next, cmd
		}
	}
	var cmd tea.Cmd
	var out *outcome
	m.cur, cmd, out = m.cur.update(msg)
	if out != nil {
		m.toast = out.text
		if name, ok := strings.CutPrefix(out.text, "theme: "); ok {
			m.themeIdx = max(slices.Index(theme.Names(), name), 0)
			m.k = newKit(m.dark, m.themeName())
			currentTheme = m.themeName()
		}
		m.cur = m.specs[m.idx].build()
	}
	return m, cmd
}

func (m Model) galleryKey(msg tea.KeyPressMsg) (Model, tea.Cmd, bool) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit, true
	case "tab":
		return m.jump(m.siblingIndex(+1)), nil, true
	case "shift+tab":
		return m.jump(m.siblingIndex(-1)), nil, true
	case "ctrl+e":
		return m.jump(m.elementIndex(+1)), nil, true
	case "ctrl+w":
		return m.jump(m.elementIndex(-1)), nil, true
	case "ctrl+r":
		return m.jump(m.idx), nil, true
	case "ctrl+t":
		m.themeIdx = (m.themeIdx + 1) % len(theme.Names())
		m.k = newKit(m.dark, m.themeName())
		currentTheme = m.themeName()
		toast := "theme: " + m.themeName()
		m = m.jump(m.idx) // theme pickers start on the new theme
		m.toast = toast
		return m, nil, true
	case "ctrl+b":
		m.dark = !m.dark
		m.k = newKit(m.dark, m.themeName())
		m.toast = map[bool]string{true: "dark background", false: "light background"}[m.dark]
		return m, nil, true
	}
	return m, nil, false
}

func (m Model) jump(i int) Model {
	m.idx = i
	m.cur = m.specs[i].build()
	m.toast = ""
	return m
}

// siblingIndex moves within the current element's variants, wrapping.
func (m Model) siblingIndex(d int) int {
	sib := m.siblings()
	pos := 0
	for i, s := range sib {
		if s == m.idx {
			pos = i
		}
	}
	return sib[(pos+d+len(sib))%len(sib)]
}

func (m Model) siblings() []int {
	var out []int
	for i, s := range m.specs {
		if s.element == m.specs[m.idx].element {
			out = append(out, i)
		}
	}
	return out
}

// elementIndex jumps to the first variant of the next or previous element.
func (m Model) elementIndex(d int) int {
	els := m.elements()
	pos := 0
	for i, e := range els {
		if e == m.specs[m.idx].element {
			pos = i
		}
	}
	want := els[(pos+d+len(els))%len(els)]
	for i, s := range m.specs {
		if s.element == want {
			return i
		}
	}
	return 0
}

func (m Model) elements() []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range m.specs {
		if !seen[s.element] {
			seen[s.element] = true
			out = append(out, s.element)
		}
	}
	return out
}

// View draws the header, the mock termwise screen with the variant, and the
// gallery's key hints.
func (m Model) View() tea.View {
	if m.w == 0 {
		return tea.NewView("")
	}
	// A theme picker that previews draws the whole gallery in its theme.
	if p, ok := m.cur.(previewer); ok {
		if name := p.previewTheme(); name != "" {
			m.k = newKit(m.dark, name)
		}
	}
	header := m.renderHeader()
	footer := m.renderFooter()
	previewH := max(m.h-lipgloss.Height(header)-lipgloss.Height(footer), 6)
	preview := m.renderPreview(previewH)
	v := tea.NewView(lipgloss.JoinVertical(lipgloss.Left, header, preview, footer))
	v.AltScreen = true
	return v
}

func (m Model) renderHeader() string {
	k := m.k
	s := m.specs[m.idx]
	var tabs []string
	for _, e := range m.elements() {
		if e == s.element {
			tabs = append(tabs, k.Accent.Bold(true).Underline(true).Render(e))
		} else {
			tabs = append(tabs, k.Faint.Render(e))
		}
	}
	line1 := k.Bold.Render(" UI gallery  ") + strings.Join(tabs, k.Faint.Render("  │  "))

	var letters []string
	for n, i := range m.siblings() {
		l := " " + string(rune('A'+n)) + " "
		if i == m.idx {
			letters = append(letters, k.Bar.Render(l))
		} else {
			letters = append(letters, k.Faint.Render(l))
		}
	}
	line2 := " " + strings.Join(letters, "") + "  " + k.Bold.Render(s.title) +
		k.Faint.Render("  — after "+s.source)
	notes := s.notes
	if s.overlay {
		notes += " Draws over the chat, which needs a layout change."
	}
	wrapped := strings.Split(lipgloss.NewStyle().Width(m.w-2).Render(notes), "\n")
	if len(wrapped) > 2 {
		wrapped = []string{wrapped[0], truncate(strings.TrimRight(wrapped[1], " ")+" "+wrapped[2], m.w-2)}
	}
	line3 := k.Faint.Render(" " + strings.Join(wrapped, "\n "))
	return lipgloss.JoinVertical(lipgloss.Left, line1, line2, line3, k.rule(m.w))
}

func (m Model) renderFooter() string {
	k := m.k
	line1 := " " + k.hints("tab", "next design", "shift+tab", "prev design", "ctrl+e/w", "next/prev element")
	line2 := " " + k.hints("ctrl+r", "reset", "ctrl+t", "theme", "ctrl+b", "light/dark", "ctrl+c", "quit")
	if m.w < minW || m.h < minH {
		line1 = " " + k.Error.Render("Best at "+strconv.Itoa(minW)+"×"+strconv.Itoa(minH)+" or larger: some designs are cut off at this size.")
	}
	if m.toast != "" {
		right := k.Accent.Bold(true).Render("→ "+m.toast) + " "
		gap := m.w - lipgloss.Width(line2) - lipgloss.Width(right)
		if gap >= 2 {
			line2 += strings.Repeat(" ", gap) + right
		} else {
			line1 = truncate(" "+right, m.w)
		}
	}
	return k.rule(m.w) + "\n" + truncate(line1, m.w) + "\n" + truncate(line2, m.w)
}
