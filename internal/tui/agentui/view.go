package agentui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// View implements tea.Model. MouseMode is set per-frame (v2 moved mouse and
// keyboard setup off program options onto the view); basic Kitty keyboard
// disambiguation — which delivers a distinct Shift+Enter on capable terminals —
// is enabled by bubbletea automatically.
func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.MouseMode = tea.MouseModeCellMotion
	if m.resize.probing {
		// Shown for one probe after a resize: the terminal reports where
		// it is, which is the frame's top row.
		v.Cursor = tea.NewCursor(0, 0)
	}
	return v
}

// render composes the TUI string for the current state.
func (m Model) render() string {
	if m.quitting {
		return ""
	}
	if !m.ready {
		return "Loading...\n"
	}
	view := m.renderedView()
	if m.selection.has() {
		view = applySelectionToView(view, m.selection)
	}
	return view
}

// renderedView composes the TUI block without selection highlight. Used by
// both View() and the copy path so they share the same row layout.
func (m Model) renderedView() string {
	vpW, _ := m.viewportDims()
	sep := m.renderer.styles.Separator.Render(strings.Repeat("─", m.width))

	var inputSection string
	if m.showHelp {
		inputSection = lipgloss.JoinVertical(lipgloss.Left,
			sep,
			m.renderHelpOverlay(),
			sep,
		)
	} else {
		inputSection = lipgloss.JoinVertical(lipgloss.Left,
			sep,
			m.renderInputRow(vpW),
			sep,
		)
	}
	// A completion dropdown takes the status line's spot while it's open, so the
	// list sits flush under the bottom separator.
	bottom := m.renderStatusLine()
	if m.state == stateIdle {
		if matches, cursor := m.visibleDropdown(); len(matches) > 0 {
			bottom = m.renderSlashDropdown(matches, cursor)
		}
	}
	// The viewport's height depends on the state (see viewportDims); size a
	// copy for this frame rather than tracking every state change.
	vp := m.vp
	if _, h := m.viewportDims(); vp.Height() != h {
		vp.SetHeight(h)
		if !m.userScrolled {
			vp.GotoBottom()
		}
	}
	parts := []string{m.renderHeader(m.width), vp.View()}
	if working := m.renderWorking(vpW); working != "" {
		parts = append(parts, working) // its trailing newline is the blank row
	}
	return lipgloss.JoinVertical(lipgloss.Left, append(parts, inputSection, bottom)...)
}

// renderHeader renders the top title line: the name in accent, then a dim
// rule carrying the scroll position when scrolled and the model at its end.
//
//	termwise ─────────────────────── ↓ 40% ── Haiku 5.5 · high ─
func (m Model) renderHeader(w int) string {
	dim := m.renderer.styles.Header
	title := m.renderer.styles.HeaderTitle.Render(" termwise ")
	model := m.modelShortName()
	if eff := m.effectiveEffort(); eff != "" {
		model += " · " + effortLabel(eff)
	}
	right := dim.Render(" " + model + " ─")
	if m.userScrolled {
		pct := int(m.vp.ScrollPercent() * 100)
		right = dim.Render(fmt.Sprintf(" ↓ %d%% ──", pct)) + right
	}
	fill := w - lipgloss.Width(title) - lipgloss.Width(right)
	if fill < 1 {
		// Too narrow for the model: keep the name and the rule.
		return title + dim.Render(strings.Repeat("─", max(w-lipgloss.Width(title), 0)))
	}
	return title + dim.Render(strings.Repeat("─", fill)) + right
}

// renderInputRow delegates to the active mode for the bottom input area.
func (m Model) renderInputRow(vpW int) string {
	md := modeFor(m.state)
	if md == nil {
		return ""
	}
	return md.renderInputRow(m, vpW)
}

// wrapToWidth breaks a single line into segments no wider than width, breaking
// at a space where one is available and hard-breaking a long unbroken token
// (a URL, a base64 blob) otherwise. Continuation segments are indented so a
// wrapped command still reads as one command. Always returns at least one
// segment, so an empty line still renders a row.
func wrapToWidth(s string, width int) []string {
	const contIndent = "  "

	if width <= 0 {
		return []string{s}
	}
	if lipgloss.Width(s) <= width {
		return []string{s}
	}

	var out []string
	runes := []rune(s)
	indent := ""
	for len(runes) > 0 {
		limit := width - len([]rune(indent))
		if limit < 1 {
			limit = 1
		}
		if len(runes) <= limit {
			out = append(out, indent+string(runes))
			break
		}
		// Prefer the last space inside the limit so words stay intact.
		cut := -1
		for i := limit; i > 0; i-- {
			if runes[i-1] == ' ' {
				cut = i
				break
			}
		}
		if cut <= 0 {
			cut = limit // one long token: hard-break it
		}
		out = append(out, indent+strings.TrimRight(string(runes[:cut]), " "))
		runes = runes[cut:]
		// Drop leading spaces on the next segment; the indent supplies the offset.
		for len(runes) > 0 && runes[0] == ' ' {
			runes = runes[1:]
		}
		indent = contIndent
	}
	return out
}

// renderHelpOverlay renders a contextual key-binding reference. The active
// mode supplies its own binding list.
func (m Model) renderHelpOverlay() string {
	md := modeFor(m.state)
	if md == nil {
		return ""
	}
	// ?/ctrl+c are handled globally in Model.handleKey, so they're appended here
	// once rather than repeated in every mode's binding list.
	bindings := append(md.helpBindings(m),
		binding{"?", "close help"},
		binding{"ctrl+c", "quit"},
	)

	const keyColW = 14
	var sb strings.Builder
	for _, b := range bindings {
		key := m.renderer.styles.HelpKey.Render(b.key)
		desc := m.renderer.styles.HelpDesc.Render(b.desc)
		pad := max(keyColW-lipgloss.Width(b.key), 1)
		sb.WriteString("  " + key + strings.Repeat(" ", pad) + desc + "\n")
	}
	return strings.TrimRight(sb.String(), "\n")
}

// renderStatusLine renders a one-line status bar below the input box: the
// conversation's size on the left, the folder on the right. A notice (a
// copy, "Esc again to clear") takes the folder's place while it shows.
//
//	4,842 tok                                       ~/Projects/termwise
//
// The token count is the conversation's size as the provider last counted
// it, which is what fills the context window.
func (m Model) renderStatusLine() string {
	hints := m.renderer.styles.ActionHints
	left := " " + formatTokens(m.contextTokens) + " tok"
	if m.providerName == "chatgpt" {
		// OpenAI asks apps to say when requests draw on the user's plan.
		left += " · Using ChatGPT plan"
	}
	leftStr := hints.Render(left)

	var rightStr string
	switch {
	case !m.copyToastUntil.IsZero() && time.Now().Before(m.copyToastUntil):
		rightStr = m.renderer.styles.CopyToast.Render(" ✓ " + m.copyToastMsg + " ")
	case !m.lastEscAt.IsZero():
		rightStr = hints.Render("Esc again to clear ")
	default:
		room := m.width - lipgloss.Width(leftStr) - 3
		if dir := m.workDir; room > 4 {
			if lipgloss.Width(dir) > room {
				r := []rune(dir)
				dir = "…" + string(r[len(r)-room+1:])
			}
			rightStr = hints.Render(dir + " ")
		}
	}

	pad := max(m.width-lipgloss.Width(leftStr)-lipgloss.Width(rightStr), 0)
	return leftStr + strings.Repeat(" ", pad) + rightStr
}

func effortLabel(effort string) string {
	if effort == "medium" {
		return "med"
	}
	return effort
}

func formatTokens(n int) string {
	if n < 1000 {
		return fmt.Sprintf("%d", n)
	}
	return fmt.Sprintf("%d,%03d", n/1000, n%1000)
}
