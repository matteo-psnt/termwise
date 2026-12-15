package gallery

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// setupCards is Crush's flow: a dialog listing providers; OpenAI asks "How
// would you like to authenticate?" with two side-by-side cards (ChatGPT
// account or API key); the key field's title and prompt glyph change as the
// key is checked. Crush shows the key in the clear, as here.
type setupCards struct{ f setupFlow }

func newSetupCards() variant {
	f := newSetupFlow(func(p fxProvider) []method {
		switch {
		case p.Name == "openai":
			return []method{
				{id: "login", title: "ChatGPT Account\nwith Subscription"},
				{id: "keychain", title: "API Key"},
			}
		case p.Auth == "none":
			return []method{{id: "url", title: "Server URL"}}
		}
		return []method{{id: "keychain", title: "API Key"}}
	})
	// The ChatGPT plan is a way into OpenAI here, not its own row.
	var keep []fxProvider
	for _, p := range f.provs {
		if p.Name != "chatgpt" {
			keep = append(keep, p)
		}
	}
	f.provs = keep
	f.pc = cursor{n: len(keep)}
	return setupCards{f: f}
}

func (v setupCards) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	if key, ok := msg.(tea.KeyPressMsg); ok && v.f.step == stepMethod {
		switch key.String() {
		case "left", "right", "tab":
			v.f.mc = v.f.mc.wrapMove(1)
			return v, nil, nil
		}
	}
	f, cmd, out := v.f.handle(msg)
	if f.step == stepValue {
		f.in.mask = false
	}
	v.f = f
	return v, cmd, out
}

func (v setupCards) view(k kit, w, _ int) string {
	f := v.f
	inner := w - 4
	var body []string
	switch f.step {
	case stepProvider:
		body = v.providers(k, inner)
	case stepMethod:
		body = v.cards(k, inner)
	case stepValue, stepVerify, stepDone:
		if f.method.id == "login" {
			body = v.browser(k, inner)
		} else {
			body = v.keyField(k, inner)
		}
	case stepBrowser:
		body = v.browser(k, inner)
	}
	return k.box(w, strings.Join(body, "\n"))
}

func (v setupCards) providers(k kit, inner int) []string {
	f := v.f
	lines := []string{dialogTitle(k, "Connect Provider", inner), ""}
	for i, p := range f.provs {
		badge := ""
		if p.configured() {
			badge = "✓ Configured"
		}
		gap := max(inner-2-lipgloss.Width(p.Display)-lipgloss.Width(badge)-1, 1)
		if i == f.pc.pos {
			lines = append(lines, k.Bar.Render(pad(" "+p.Display+strings.Repeat(" ", gap)+badge+" ", inner)))
		} else {
			lines = append(lines, " "+p.Display+strings.Repeat(" ", gap)+k.Success.Render(badge))
		}
	}
	return append(lines, "", k.hints("↑↓", "choose", "enter", "connect", "esc", "close"))
}

func (v setupCards) cards(k kit, inner int) []string {
	f := v.f
	cw := min((inner-2)/2, 30)
	var cards []string
	for i, m := range f.methods {
		st := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(k.border).
			Width(cw).Height(4).Align(lipgloss.Center, lipgloss.Center)
		text := m.title
		if i == f.mc.pos {
			st = st.BorderForeground(k.success).Foreground(k.success).Bold(true)
		} else {
			text = k.Faint.Render(text)
		}
		cards = append(cards, st.Render(text))
	}
	row := lipgloss.JoinHorizontal(lipgloss.Top, cards[0], "  ", cards[1])
	row = lipgloss.PlaceHorizontal(inner, lipgloss.Center, row)
	return []string{
		dialogTitle(k, "Connect "+f.prov.Display, inner), "",
		"How would you like to authenticate?", "",
		row, "",
		k.hints("←/→", "choose", "enter", "accept", "esc", "back"),
	}
}

func (v setupCards) keyField(k kit, inner int) []string {
	f := v.f
	name := k.Accent.Bold(true).Render(f.prov.Display + " Key")
	var title, glyph string
	switch {
	case f.step == stepVerify:
		title, glyph = "Verifying your "+name+"...", k.Accent.Render(f.spinner()+" ")
	case f.step == stepDone:
		title, glyph = name+" validated.", k.Success.Render("✓ ")
	case f.err != "":
		title, glyph = k.Error.Render("Invalid ")+name+k.Error.Render(". Try again?"), k.Error.Render("✗ ")
	default:
		title, glyph = "Enter your "+name+".", k.Accent.Render("> ")
	}
	field := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(k.border).
		Width(inner).Render(glyph + f.in.render(k, "Paste your key...", f.step == stepValue))
	hint := k.hints("enter", "submit", "esc", "back")
	if f.step == stepDone {
		hint = k.hints("enter", "continue")
	}
	return []string{
		title, "", field, "",
		k.Faint.Render("This will be saved in your macOS Keychain as ") + "termwise-" + f.prov.Name,
		"", hint,
	}
}

func (v setupCards) browser(k kit, inner int) []string {
	f := v.f
	lines := []string{dialogTitle(k, "Sign in with ChatGPT", inner), ""}
	switch f.step {
	case stepVerify:
		lines = append(lines, k.Accent.Render(f.spinner())+" Waiting for you to finish in the browser...")
	case stepDone:
		lines = append(lines, k.Success.Render("✓ Authentication successful!"), "",
			k.Faint.Render("Signed in. Requests will use your ChatGPT plan."))
	default:
		lines = append(lines, "Press "+k.Key.Render("enter")+" to open the browser and authenticate.", "",
			k.Faint.Render("Browser not opening? Pay a visit to:"),
			k.Accent.Underline(true).Render(truncate(fakeURL, inner)))
	}
	return append(lines, "", k.hints("enter", "open browser", "c", "copy url", "esc", "back"))
}
