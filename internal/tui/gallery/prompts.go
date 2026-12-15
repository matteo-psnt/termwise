package gallery

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// The agent's ask tool: a question with options and a free-text answer.
var (
	askQuestion = "Which file should the alias go in?"
	askOptions  = []string{"~/.zshrc", "~/.zprofile", "~/.config/zsh/aliases.zsh"}
)

// askToday reproduces today's ask picker: plain rows and an Other: field.
type askToday struct {
	c     cursor
	other lineInput
}

func newAskToday() variant { return askToday{c: cursor{n: len(askOptions) + 1}} }

func (v askToday) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return v, nil, nil
	}
	onOther := v.c.pos == len(askOptions)
	switch key.String() {
	case "up":
		v.c = v.c.move(-1)
	case "down":
		v.c = v.c.move(1)
	case "esc":
		return v, nil, done("answer: User cancelled")
	case "enter":
		if onOther {
			if v.other.value != "" {
				return v, nil, done("answer: " + v.other.value)
			}
			return v, nil, nil
		}
		return v, nil, done("answer: " + askOptions[v.c.pos])
	default:
		if onOther {
			v.other, _ = v.other.key(key)
		}
	}
	return v, nil, nil
}

func (v askToday) view(k kit, _, _ int) string {
	var b strings.Builder
	b.WriteString(k.Accent.Render("◆ ") + askQuestion + "\n\n")
	for i, o := range askOptions {
		c := "  "
		if i == v.c.pos {
			c = "> "
		}
		b.WriteString(c + o + "\n")
	}
	c := "  "
	if v.c.pos == len(askOptions) {
		c = "> "
	}
	b.WriteString(c + "Other: " + v.other.value)
	if v.c.pos == len(askOptions) {
		b.WriteString("█")
	}
	return b.String()
}

// askNumbered is Codex's and Claude Code's shape: numbered options with a
// key each, the free answer as the last row you type straight into, and esc
// named on the row it stands for.
type askNumbered struct {
	c     cursor
	other lineInput
}

func newAskNumbered() variant { return askNumbered{c: cursor{n: len(askOptions) + 2}} }

func (v askNumbered) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return v, nil, nil
	}
	typeRow := len(askOptions)
	if c, moved := navKey(v.c, key, false); moved {
		v.c = c
		return v, nil, nil
	}
	s := key.String()
	switch {
	case s == "esc":
		return v, nil, done("answer: (skipped, the agent decides)")
	case s == "enter" && v.c.pos == typeRow:
		if v.other.value != "" {
			return v, nil, done("answer: " + v.other.value)
		}
	case s == "enter" && v.c.pos == typeRow+1:
		return v, nil, done("answer: (skipped, the agent decides)")
	case s == "enter":
		return v, nil, done("answer: " + askOptions[v.c.pos])
	case v.c.pos == typeRow:
		v.other, _ = v.other.key(key)
	default:
		if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= len(askOptions) {
			return v, nil, done("answer: " + askOptions[n-1])
		}
		// Typing anywhere jumps to the free-text row.
		if in, changed := v.other.key(key); changed {
			v.other = in
			v.c.pos = typeRow
		}
	}
	return v, nil, nil
}

func (v askNumbered) view(k kit, _, _ int) string {
	var b strings.Builder
	b.WriteString(" " + k.Bold.Render(askQuestion) + "\n\n")
	row := func(i int, text string) {
		mark := "  "
		if i == v.c.pos {
			mark = k.Accent.Render("❯ ")
			text = k.Accent.Render(text)
		}
		b.WriteString(" " + mark + text + "\n")
	}
	for i, o := range askOptions {
		row(i, strconv.Itoa(i+1)+". "+o)
	}
	typeRow := len(askOptions)
	field := v.other.render(k, "Type something else…", v.c.pos == typeRow)
	mark := "  "
	if v.c.pos == typeRow {
		mark = k.Accent.Render("❯ ")
	}
	b.WriteString(" " + mark + strconv.Itoa(typeRow+1) + ". " + field + "\n")
	row(typeRow+1, strconv.Itoa(typeRow+2)+". Skip, let termwise decide "+k.Faint.Render("(esc)"))
	b.WriteString("\n " + k.Faint.Render("Press enter to confirm or esc to skip"))
	return b.String()
}

// askCard is Gemini's ask dialog: a bordered card with a ? header, radio
// rows with numbers and a custom-value row at the end.
type askCard struct {
	c     cursor
	other lineInput
}

func newAskCard() variant { return askCard{c: cursor{n: len(askOptions) + 1}} }

func (v askCard) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return v, nil, nil
	}
	if c, moved := navKey(v.c, key, true); moved {
		v.c = c
		return v, nil, nil
	}
	onOther := v.c.pos == len(askOptions)
	s := key.String()
	switch {
	case s == "esc":
		return v, nil, done("answer: User cancelled")
	case s == "enter" && onOther:
		if v.other.value != "" {
			return v, nil, done("answer: " + v.other.value)
		}
	case s == "enter":
		return v, nil, done("answer: " + askOptions[v.c.pos])
	case onOther:
		v.other, _ = v.other.key(key)
	default:
		if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= len(askOptions) {
			v.c.pos = n - 1
		}
	}
	return v, nil, nil
}

func (v askCard) view(k kit, w, _ int) string {
	lines := []string{k.Accent.Bold(true).Render("? ") + k.Bold.Render("ask") + k.Faint.Render("  question from termwise"), "", askQuestion, ""}
	for i, o := range askOptions {
		dot := "  "
		label := strconv.Itoa(i+1) + ". " + o
		if i == v.c.pos {
			dot = k.Accent.Render("● ")
			label = k.Accent.Render(label)
		}
		lines = append(lines, dot+label)
	}
	dot := "  "
	if v.c.pos == len(askOptions) {
		dot = k.Accent.Render("● ")
	}
	lines = append(lines, dot+strconv.Itoa(len(askOptions)+1)+". "+v.other.render(k, "Enter a custom value", v.c.pos == len(askOptions)),
		"", k.Faint.Render("Enter to select · ↑/↓ to move · Esc to cancel"))
	return k.box(min(w, 70), strings.Join(lines, "\n"))
}

// The command the agent proposes at the end of a turn.
const proposed = "kill 4121"

// proposalToday reproduces today's proposal box and hint row.
type proposalToday struct{}

func newProposalToday() variant { return proposalToday{} }

func (v proposalToday) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "enter", "1":
			return v, nil, done("accepted: put on the shell prompt")
		case "esc", "2":
			return v, nil, done("dismissed")
		case "e", "3":
			return v, nil, done("edit command")
		}
	}
	return v, nil, nil
}

func (proposalToday) view(k kit, w, _ int) string {
	return commandBox(k, "suggested command", "$ "+proposed, w) + "\n" +
		k.Faint.Render("  [↵] accept command   [esc] dismiss   [e] edit command")
}

// commandBox is termwise's titled box around a command.
func commandBox(k kit, label, content string, w int) string {
	inner := max(w-2, 1)
	top := "╭─ " + label + " " + strings.Repeat("─", max(inner-lipgloss.Width(label)-3, 1)) + "╮"
	mid := "│  " + content + strings.Repeat(" ", max(inner-2-lipgloss.Width(content), 0)) + "│"
	bot := "╰" + strings.Repeat("─", inner) + "╯"
	return k.Accent.Render(top + "\n" + mid + "\n" + bot)
}

// proposalNumbered is Codex's approval prompt: the command, then numbered
// choices with a letter key each; the last one names esc and asks what to do
// instead.
type proposalNumbered struct {
	c       cursor
	telling bool
	reason  lineInput
}

func newProposalNumbered() variant { return proposalNumbered{c: cursor{n: 3}} }

func (v proposalNumbered) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return v, nil, nil
	}
	if v.telling {
		switch key.String() {
		case "enter":
			return v, nil, done("sent back to the agent: " + v.reason.value)
		case "esc":
			v.telling = false
		default:
			v.reason, _ = v.reason.key(key)
		}
		return v, nil, nil
	}
	if c, moved := navKey(v.c, key, false); moved {
		v.c = c
		return v, nil, nil
	}
	pick := -1
	switch key.String() {
	case "y", "1":
		pick = 0
	case "e", "2":
		pick = 1
	case "esc", "n", "3":
		pick = 2
	case "enter":
		pick = v.c.pos
	}
	switch pick {
	case 0:
		return v, nil, done("accepted: put on the shell prompt")
	case 1:
		return v, nil, done("edit command")
	case 2:
		v.telling = true
	}
	return v, nil, nil
}

func (v proposalNumbered) view(k kit, _, _ int) string {
	var b strings.Builder
	b.WriteString("  " + k.Bold.Render("Put this command on your prompt?") + "\n\n")
	b.WriteString("  " + k.Faint.Render("$ ") + k.Bold.Render(proposed) + "\n\n")
	if v.telling {
		b.WriteString("  What should termwise do instead?\n")
		b.WriteString("  " + k.Accent.Render("› ") + v.reason.render(k, "e.g. use pkill node instead", true) + "\n\n")
		b.WriteString("  " + k.Faint.Render("enter to send · esc to go back"))
		return b.String()
	}
	opts := []string{
		"Yes, put it on my prompt " + k.Faint.Render("(y)"),
		"Edit it first " + k.Faint.Render("(e)"),
		"No, and tell termwise what to do differently " + k.Faint.Render("(esc)"),
	}
	for i, o := range opts {
		mark := "  "
		label := strconv.Itoa(i+1) + ". " + o
		if i == v.c.pos {
			mark = k.Accent.Render("› ")
			label = k.Accent.Render(strconv.Itoa(i+1)+". ") + o
		}
		b.WriteString("  " + mark + label + "\n")
	}
	b.WriteString("\n  " + k.Faint.Render("Press enter to confirm or esc to cancel"))
	return b.String()
}

// proposalButtons is OpenCode's permission bar, with Crush's buttons: a card
// with a coloured left edge, the command, and a row of buttons chosen with
// ←/→ or their underlined letter. Dismiss asks for a reason next.
type proposalButtons struct {
	at      int
	telling bool
	reason  lineInput
}

var proposalButtonLabels = []string{"Accept", "Edit", "Dismiss"}

func newProposalButtons() variant { return proposalButtons{} }

func (v proposalButtons) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return v, nil, nil
	}
	if v.telling {
		switch key.String() {
		case "enter":
			return v, nil, done("dismissed, told the agent: " + v.reason.value)
		case "esc":
			return v, nil, done("dismissed")
		default:
			v.reason, _ = v.reason.key(key)
		}
		return v, nil, nil
	}
	pick := -1
	switch key.String() {
	case "left", "shift+tab":
		v.at = (v.at + len(proposalButtonLabels) - 1) % len(proposalButtonLabels)
	case "right":
		v.at = (v.at + 1) % len(proposalButtonLabels)
	case "a":
		pick = 0
	case "e":
		pick = 1
	case "d", "esc":
		pick = 2
	case "enter":
		pick = v.at
	}
	switch pick {
	case 0:
		return v, nil, done("accepted: put on the shell prompt")
	case 1:
		return v, nil, done("edit command")
	case 2:
		v.telling = true
	}
	return v, nil, nil
}

func (v proposalButtons) view(k kit, w, _ int) string {
	edge := lipgloss.NewStyle().Border(lipgloss.ThickBorder(), false, false, false, true).
		BorderForeground(k.accent).PaddingLeft(1).Width(min(w-2, 80))
	if v.telling {
		edge = edge.BorderForeground(k.errc)
		return indent(edge.Render(k.Error.Render("Why not?")+k.Faint.Render(" (optional, goes back to termwise)")+"\n"+
			v.reason.render(k, "e.g. use pkill node instead", true)+"\n\n"+
			k.Faint.Render("enter confirm · esc skip")), 1)
	}
	var btns []string
	for i, l := range proposalButtonLabels {
		label := k.Bold.Underline(true).Render(l[:1]) + l[1:]
		st := lipgloss.NewStyle().Padding(0, 2)
		if i == v.at {
			st = st.Background(k.accent).Foreground(lipgloss.Color(map[bool]string{true: "#1A1B26", false: "#FFFFFF"}[k.dark])).Bold(true)
			label = lipgloss.NewStyle().Underline(true).Render(l[:1]) + l[1:]
		} else {
			st = st.Foreground(k.muted)
		}
		btns = append(btns, st.Render(label))
	}
	row := strings.Join(btns, " ")
	hint := k.Faint.Render("⇆ select · enter confirm")
	gap := max(min(w-2, 80)-3-lipgloss.Width(row)-lipgloss.Width(hint), 2)
	body := k.Accent.Render("△ ") + k.Bold.Render("Suggested command") + "\n\n" +
		"$ " + k.Bold.Render(proposed) + "\n\n" + row + strings.Repeat(" ", gap) + hint
	return indent(edge.Render(body), 1)
}
