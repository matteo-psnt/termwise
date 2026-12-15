package gallery

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// setupToday reproduces `tw config`'s add-provider wizard: providers that
// aren't set up yet (ChatGPT is left out: it's `tw login chatgpt`), then the
// method, then the value.
type setupToday struct{ f setupFlow }

func newSetupToday() variant {
	f := newSetupFlow(func(p fxProvider) []method {
		if p.Auth == "none" {
			return []method{{id: "url", title: "Base URL"}}
		}
		return []method{
			{id: "env", title: "Environment variable"},
			{id: "keychain", title: "macOS Keychain"},
			{id: "cmd", title: "Shell command"},
		}
	})
	var keep []fxProvider
	for _, p := range f.provs {
		if !p.configured() && p.Auth != "login" {
			keep = append(keep, p)
		}
	}
	f.provs = keep
	f.pc = cursor{n: len(keep)}
	return setupToday{f: f}
}

func (v setupToday) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	f, cmd, out := v.f.handle(msg)
	v.f = f
	return v, cmd, out
}

func (v setupToday) view(k kit, w, _ int) string {
	f := v.f
	var b strings.Builder
	b.WriteString(k.Bold.Render("termwise setup") + "\n\n")
	sel := func(i, at int, label string) string {
		if i == at {
			return k.Accent.Bold(true).Render("▶ "+label) + "\n"
		}
		return "  " + label + "\n"
	}
	switch f.step {
	case stepProvider:
		b.WriteString("Choose a provider:\n\n")
		for i, p := range f.provs {
			b.WriteString(sel(i, f.pc.pos, p.Display))
		}
		b.WriteString("\n" + k.Faint.Render("↑/↓ move   enter select   q quit"))
	case stepMethod:
		b.WriteString("Auth method for " + k.Bold.Render(f.prov.Name) + ":\n\n")
		for i, m := range f.methods {
			b.WriteString(sel(i, f.mc.pos, m.title))
		}
		b.WriteString("\n" + k.Faint.Render("↑/↓ move   enter select   esc back   q quit"))
	case stepValue:
		text := map[string][2]string{
			"env":      {"Environment variable name", "the env var that holds your API key"},
			"keychain": {"API key", "will be stored securely in macOS Keychain"},
			"cmd":      {"Shell command", "command whose stdout is the API key"},
			"url":      {"Base URL", "leave blank for default"},
		}[f.method.id]
		label, hint := text[0], text[1]
		b.WriteString(label + ":\n\n> " + f.in.render(k, "sk-...", true) + "\n\n")
		b.WriteString(k.Faint.Italic(true).Render(hint))
		if f.err != "" {
			b.WriteString("\n\n" + k.Error.Render("Error: "+f.err))
		}
		b.WriteString("\n\n" + k.Faint.Render("enter confirm   esc back"))
	case stepVerify:
		b.WriteString(k.Accent.Render(f.spinner()) + " Connecting to " + f.prov.Name + "...")
	case stepDone:
		b.WriteString(k.Success.Render("✓ Done!") + "\n\n")
		b.WriteString("termwise is configured with " + k.Bold.Render(f.prov.Name) + ".\n\n")
		b.WriteString(k.Faint.Render("press any key to continue"))
	}
	return k.box(min(w, 60), b.String())
}
