package gallery

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// setupNumbered is Codex's onboarding: one numbered list of ways in, each
// with a dimmed second line about billing, the less common providers behind
// "Other providers". A key found in the environment is offered instead of
// pasting one.
type setupNumbered struct {
	f       setupFlow
	inOther bool
}

var numberedTop = []string{"chatgpt", "anthropic", "openai"}

func newSetupNumbered() variant {
	f := newSetupFlow(func(p fxProvider) []method {
		switch p.Auth {
		case "login":
			return []method{{id: "login"}}
		case "none":
			return []method{{id: "url"}}
		}
		return []method{{id: "keychain"}}
	})
	v := setupNumbered{f: f}
	return v.list(false)
}

// list swaps between the top options and the "Other providers" list.
func (v setupNumbered) list(other bool) setupNumbered {
	var out []fxProvider
	for _, p := range fxProviders() {
		if other && !slices.Contains(numberedTop, p.Name) {
			out = append(out, p)
		}
	}
	for _, n := range numberedTop {
		for _, p := range fxProviders() {
			if !other && p.Name == n {
				out = append(out, p)
			}
		}
	}
	if !other {
		out = append(out, fxProvider{Name: "other", Display: "Other providers"})
	}
	v.inOther = other
	v.f.provs = out
	v.f.pc = cursor{n: len(out)}
	return v
}

func (v setupNumbered) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	key, isKey := msg.(tea.KeyPressMsg)
	if isKey && v.f.step == stepProvider {
		s := key.String()
		if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= len(v.f.provs) {
			v.f.pc.pos = n - 1
			s = "enter"
		}
		switch {
		case s == "enter" && v.f.provs[v.f.pc.pos].Name == "other":
			return v.list(true), nil, nil
		case s == "esc" && v.inOther:
			return v.list(false), nil, nil
		case s == "enter":
			f, cmd := v.f.pickProvider(v.f.provs[v.f.pc.pos])
			v.f = f
			return v, cmd, nil
		}
	}
	// Enter on an empty field uses the key found in the environment.
	if isKey && key.String() == "enter" && v.f.step == stepValue && v.f.in.value == "" && v.f.prov.State == "env" {
		v.f.method = method{id: "env"}
		v.f.in.value = "$" + v.f.prov.EnvVar
		f, cmd := v.f.submit()
		v.f = f
		return v, cmd, nil
	}
	f, cmd, out := v.f.handle(msg)
	v.f = f
	return v, cmd, out
}

func (v setupNumbered) view(k kit, w, _ int) string {
	f := v.f
	switch f.step {
	case stepValue, stepVerify, stepDone:
		if f.method.id != "login" {
			return v.keyView(k, w)
		}
		return v.browserView(k, w)
	case stepBrowser:
		return v.browserView(k, w)
	}
	var b strings.Builder
	if v.inOther {
		b.WriteString("  " + k.Bold.Render("Other providers") + "\n\n")
	} else {
		b.WriteString("  " + k.Bold.Render("Connect termwise to a model") + "\n")
		b.WriteString("  " + k.Faint.Render("Sign in with ChatGPT to use your plan, or connect an API key for usage-based billing") + "\n\n")
	}
	for i, p := range f.provs {
		title, desc := numberedText(p)
		mark := "  "
		line := strconv.Itoa(i+1) + ". " + title
		if i == f.pc.pos {
			mark = k.Accent.Render("> ")
			line = k.Accent.Render(line)
		}
		if p.configured() {
			line += "  " + k.Success.Render(stateLine(p))
		}
		b.WriteString(mark + line + "\n")
		b.WriteString("     " + k.Faint.Render(desc) + "\n\n")
	}
	if v.inOther {
		b.WriteString("  " + k.Faint.Render("Press enter to continue · esc to go back"))
	} else {
		b.WriteString("  " + k.Faint.Render("Press enter to continue"))
	}
	return b.String()
}

func numberedText(p fxProvider) (string, string) {
	switch p.Name {
	case "chatgpt":
		return "Sign in with ChatGPT", "Usage included with Plus, Pro, Business, and Enterprise plans"
	case "anthropic":
		return "Anthropic API key", "Claude models · pay for what you use"
	case "openai":
		return "OpenAI API key", "GPT models · pay for what you use"
	case "other":
		return "Other providers", "OpenRouter, Groq, DeepSeek, or a local Ollama"
	case "ollama":
		return "Ollama", "Models running on this machine · free"
	}
	return p.Display + " API key", "Pay for what you use"
}

func (v setupNumbered) keyView(k kit, w int) string {
	f := v.f
	var b strings.Builder
	b.WriteString("  " + k.Bold.Render("Connect "+f.prov.Display) + "\n\n")
	if f.prov.State == "env" && f.step == stepValue {
		b.WriteString("  " + k.Success.Render("Detected "+f.prov.EnvVar+" environment variable.") + "\n")
		b.WriteString("  " + k.Faint.Render("Press enter to use it, or paste a different key to use another account.") + "\n\n")
	}
	label := "API key"
	placeholder := "Paste or type your API key"
	if f.method.id == "url" {
		label, placeholder = "Server URL", "http://localhost:11434/v1"
	}
	inner := f.in.render(k, placeholder, f.step == stepValue)
	if f.step == stepVerify {
		inner = k.Accent.Render(f.spinner()) + " Checking with " + f.prov.Display + "…"
	}
	if f.step == stepDone {
		inner = k.Success.Render("✓ Connected")
	}
	field := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(k.accent).
		Width(min(w-4, 72)).Render(k.Accent.Render(label) + "\n" + inner)
	b.WriteString(indent(field, 2) + "\n")
	if f.err != "" {
		b.WriteString("  " + k.Error.Render(f.err) + "\n")
	}
	b.WriteString("\n")
	switch f.step {
	case stepDone:
		b.WriteString("  " + k.Faint.Render("Saved to the macOS Keychain. Press enter to continue"))
	default:
		b.WriteString("  " + k.Faint.Render("Press enter to continue · esc to go back"))
	}
	return b.String()
}

func (v setupNumbered) browserView(k kit, w int) string {
	f := v.f
	var b strings.Builder
	switch f.step {
	case stepDone:
		b.WriteString("  " + k.Success.Render("✓ Signed in with your ChatGPT account") + "\n\n")
		b.WriteString("  " + k.Faint.Render("Requests now use your plan's usage. Press enter to continue"))
		return b.String()
	case stepVerify:
		b.WriteString("  " + k.Accent.Render(f.spinner()) + " " + k.Bold.Render("Finish signing in via your browser") + "\n\n")
	default:
		b.WriteString("  " + k.Bold.Render("Sign in with ChatGPT") + "\n\n")
		b.WriteString("  " + k.Faint.Render("Press enter to open your browser.") + "\n\n")
	}
	b.WriteString("  " + k.Faint.Render("If the link doesn't open automatically, press c to copy it:") + "\n")
	b.WriteString("  " + k.Accent.Underline(true).Render(truncate(fakeURL, w-4)) + "\n\n")
	b.WriteString("  " + k.Faint.Render("esc to go back"))
	return b.String()
}

func indent(s string, n int) string {
	p := strings.Repeat(" ", n)
	return p + strings.ReplaceAll(s, "\n", "\n"+p)
}
