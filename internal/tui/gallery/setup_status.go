package gallery

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// setupStatus is Pi's /login with OpenCode's grouping: an inline list of every
// provider with its state after the name (✓ env: VAR, ✓ signed in,
// • not configured), Connected first. Enter on one lists the ways to connect
// it; a connected one can also be disconnected, with a second press to
// confirm.
type setupStatus struct {
	f       setupFlow
	confirm bool // "Disconnect" pressed once
}

func newSetupStatus() variant {
	f := newSetupFlow(func(p fxProvider) []method {
		ms := defaultMethods(p)
		if p.configured() {
			ms = append(ms, method{id: "remove", title: "Disconnect", desc: "Forget the stored key or sign out"})
		}
		return ms
	})
	// Connected first, then the rest, as OpenCode groups them.
	var conn, avail []fxProvider
	for _, p := range f.provs {
		if p.configured() {
			conn = append(conn, p)
		} else {
			avail = append(avail, p)
		}
	}
	f.provs = slices.Concat(conn, avail)
	return setupStatus{f: f}
}

func (v setupStatus) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	if key, ok := msg.(tea.KeyPressMsg); ok && v.f.step == stepMethod {
		m := v.f.methods[v.f.mc.pos]
		switch {
		case key.String() == "enter" && m.id == "remove" && v.confirm:
			return v, nil, done("disconnected " + v.f.prov.Display + " (nothing was changed)")
		case key.String() == "enter" && m.id == "remove":
			v.confirm = true
			return v, nil, nil
		}
		v.confirm = false
	}
	f, cmd, out := v.f.handle(msg)
	v.f = f
	return v, cmd, out
}

func (v setupStatus) view(k kit, w, _ int) string {
	f := v.f
	var b strings.Builder
	switch f.step {
	case stepProvider:
		b.WriteString(" " + k.Bold.Render("Select provider to configure:") + "\n")
		lastConn := true
		for i, p := range f.provs {
			if i == 0 || p.configured() != lastConn {
				head := "Connected"
				if !p.configured() {
					head = "Available"
				}
				b.WriteString("\n " + k.Section.Render(head) + "\n")
				lastConn = p.configured()
			}
			b.WriteString(v.providerLine(k, p, i == f.pc.pos) + "\n")
		}
		b.WriteString("\n " + k.Faint.Render("enter to configure · esc to cancel"))
	case stepMethod:
		b.WriteString(" " + k.Bold.Render("Select authentication method for "+f.prov.Display+":") + "\n\n")
		for i, m := range f.methods {
			arrow := "  "
			title := m.title
			if i == f.mc.pos {
				arrow = k.Accent.Render("→ ")
				title = k.Accent.Render(title)
			}
			if m.id == "remove" {
				title = k.Error.Render(m.title)
			}
			b.WriteString(" " + arrow + pad(title, 30) + k.Faint.Render(m.desc) + "\n")
		}
		if v.confirm {
			b.WriteString("\n " + k.Error.Render("Press enter again to disconnect "+f.prov.Display+"."))
		} else {
			b.WriteString("\n " + k.Faint.Render("enter to select · esc to go back"))
		}
	default:
		b.WriteString(v.prompt(k))
	}
	return truncateLines(b.String(), w)
}

func (setupStatus) providerLine(k kit, p fxProvider, focused bool) string {
	arrow := "  "
	name := p.Display
	if focused {
		arrow = k.Accent.Render("→ ")
		name = k.Accent.Render(name)
	}
	st := stateLine(p)
	styled := k.Faint.Render(st)
	if p.configured() {
		styled = k.Success.Render(st)
	}
	badge := ""
	switch p.Auth {
	case "login":
		badge = k.Faint.Render(" [subscription]")
	case "key":
		badge = k.Faint.Render(" [API key]")
	}
	return " " + arrow + pad(name+badge, 34) + styled
}

func (v setupStatus) prompt(k kit) string {
	f := v.f
	var b strings.Builder
	switch {
	case f.step == stepDone && f.method.id == "login":
		b.WriteString(" " + k.Success.Render("✓ Signed in to ChatGPT. Requests will use your plan."))
	case f.step == stepDone:
		b.WriteString(" " + k.Success.Render("✓ Saved "+methodNoun(f.method.id)+" for "+f.prov.Display))
		b.WriteString("\n " + k.Faint.Render("Environment variables and config.toml are unchanged."))
	case f.step == stepVerify:
		b.WriteString(" " + k.Accent.Render(f.spinner()) + " Checking " + f.prov.Display + "…")
	case f.method.id == "login":
		b.WriteString(" " + k.Bold.Render("Login to ChatGPT") + "\n\n")
		b.WriteString(" " + k.Accent.Underline(true).Render("Open the sign-in page") + k.Faint.Render("  (Cmd+click to open, or press enter)") + "\n")
		b.WriteString(" " + k.Faint.Render("Waiting for the browser to finish…"))
	default:
		label := map[string]string{
			"keychain": "Enter API key for " + f.prov.Display + ": ",
			"env":      "Environment variable: ",
			"cmd":      "Command that prints the key: ",
			"url":      "Server URL: ",
		}[f.method.id]
		b.WriteString(" " + label + f.in.render(k, "", true))
		if f.err != "" {
			b.WriteString("\n " + k.Error.Render(f.err))
		}
		b.WriteString("\n\n " + k.Faint.Render("enter to save · esc to go back"))
	}
	return b.String()
}

func methodNoun(id string) string {
	return map[string]string{"keychain": "API key", "env": "environment variable", "cmd": "key command", "url": "server URL"}[id]
}

// truncateLines cuts every line of s to w cells.
func truncateLines(s string, w int) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if lipgloss.Width(l) > w {
			lines[i] = truncate(l, w)
		}
	}
	return strings.Join(lines, "\n")
}
