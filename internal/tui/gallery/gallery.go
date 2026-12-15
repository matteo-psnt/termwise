package gallery

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/matteo-psnt/termwise/internal/theme"
)

// variant is one part of the UI with its state. update returns a non-nil
// outcome when the user finishes with it (picks, saves or cancels); the
// gallery shows the outcome and starts the part over. view draws it in a
// look; the look never changes the state, so switching looks keeps the
// screen where it is.
type variant interface {
	update(msg tea.Msg) (variant, tea.Cmd, *outcome)
	view(k kit, l look, width, height int) string
}

type outcome struct{ text string }

func done(text string) *outcome { return &outcome{text: text} }

// part is one element of the UI the gallery shows in every look.
type part struct {
	name  string
	tip   string
	build func() variant
}

var parts = []part{
	{"Model", "Short list first, every model behind \"Choose another model…\"", newModelPart},
	{"Setup", "Type a key with \"bad\" in it to see a failure", newSetupPart},
	{"Effort", "One slider", newEffortPart},
	{"Theme", "Type to filter; the whole screen previews", newThemePart},
	{"Ask", "Numbers answer directly; typing goes to your own answer", newAskPart},
	{"Command", "Dismiss asks why, and that goes back to termwise", newCommandPart},
}

// Model is the gallery program.
type Model struct {
	pi, li   int // part, look
	cur      variant
	dark     bool
	themeIdx int
	k        kit
	w, h     int
	toast    string
}

// New returns the gallery on the first part in the first look.
func New() Model {
	m := Model{dark: true}
	m.k = newKit(m.dark, m.themeName())
	currentTheme = m.themeName()
	m.cur = parts[0].build()
	return m
}

func (m Model) themeName() string { return theme.Names()[m.themeIdx] }
func (m Model) look() look        { return looks[m.li] }

// The smallest terminal every look fits in.
const minW, minH = 100, 32

// currentTheme is the gallery's theme, for the theme part to start on and
// mark as current.
var currentTheme = theme.DefaultName

// Init asks the terminal for its background so light/dark starts right.
func (Model) Init() tea.Cmd { return tea.RequestBackgroundColor }

// Update routes gallery keys and hands everything else to the part.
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
		m.cur = parts[m.pi].build()
	}
	return m, cmd
}

func (m Model) galleryKey(msg tea.KeyPressMsg) (Model, tea.Cmd, bool) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit, true
	case "tab":
		m.li = (m.li + 1) % len(looks)
		return m, nil, true
	case "shift+tab":
		m.li = (m.li + len(looks) - 1) % len(looks)
		return m, nil, true
	case "ctrl+e":
		return m.jump((m.pi + 1) % len(parts)), nil, true
	case "ctrl+w":
		return m.jump((m.pi + len(parts) - 1) % len(parts)), nil, true
	case "ctrl+r":
		return m.jump(m.pi), nil, true
	case "ctrl+t":
		m.themeIdx = (m.themeIdx + 1) % len(theme.Names())
		m.k = newKit(m.dark, m.themeName())
		currentTheme = m.themeName()
		m = m.jump(m.pi) // the theme part starts on the new theme
		m.toast = "theme: " + m.themeName()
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
	m.pi = i
	m.cur = parts[i].build()
	m.toast = ""
	return m
}

// View draws the header, the mock termwise screen with the part, and the
// gallery's key hints.
func (m Model) View() tea.View {
	if m.w == 0 {
		return tea.NewView("")
	}
	// The theme part draws the whole gallery in the theme under its cursor.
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
	var tabs []string
	for i, p := range parts {
		if i == m.pi {
			tabs = append(tabs, k.Accent.Bold(true).Underline(true).Render(p.name))
		} else {
			tabs = append(tabs, k.Faint.Render(p.name))
		}
	}
	line1 := k.Bold.Render(" UI gallery  ") + strings.Join(tabs, k.Faint.Render("  │  "))
	if tip := k.Faint.Render(parts[m.pi].tip + " "); m.w-lipgloss.Width(line1)-lipgloss.Width(tip) >= 4 {
		line1 += strings.Repeat(" ", m.w-lipgloss.Width(line1)-lipgloss.Width(tip)) + tip
	}

	var letters []string
	for i := range looks {
		l := " " + string(rune('A'+i)) + " "
		if i == m.li {
			letters = append(letters, k.Bar.Render(l))
		} else {
			letters = append(letters, k.Faint.Render(l))
		}
	}
	info := m.look().info()
	line2 := " " + strings.Join(letters, "") + "  " + k.Bold.Render(info.name) + k.Faint.Render("  — "+info.anchor)
	wrapped := strings.Split(lipgloss.NewStyle().Width(m.w-2).Render(info.notes), "\n")
	if len(wrapped) > 2 {
		wrapped = []string{wrapped[0], truncate(strings.TrimRight(wrapped[1], " ")+" "+wrapped[2], m.w-2)}
	}
	line3 := k.Faint.Render(" " + strings.Join(wrapped, "\n "))
	return lipgloss.JoinVertical(lipgloss.Left, line1, line2, line3, k.rule(m.w))
}

func (m Model) renderFooter() string {
	k := m.k
	line1 := " " + k.hints("tab", "next look", "shift+tab", "prev look", "ctrl+e/w", "next/prev part")
	line2 := " " + k.hints("ctrl+r", "reset", "ctrl+t", "theme", "ctrl+b", "light/dark", "ctrl+c", "quit")
	if m.w < minW || m.h < minH {
		line1 = " " + k.Error.Render("Best at "+strconv.Itoa(minW)+"×"+strconv.Itoa(minH)+" or larger: some looks are cut off at this size.")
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
