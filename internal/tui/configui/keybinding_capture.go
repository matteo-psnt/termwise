package configui

import (
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/keybinding"
	"github.com/matteo-psnt/termwise/internal/tui/look"
)

type keybindingModel struct {
	styles     configStyles
	current    string // displayed before capture
	captured   string
	confirming bool
	refused    string // why the last key pressed can't be used

	result    string
	done      bool
	cancelled bool
}

func newKeybindingCapture(current string, styles configStyles) keybindingModel {
	return keybindingModel{styles: styles, current: current}
}

func (keybindingModel) Init() tea.Cmd { return nil }

func (m keybindingModel) Update(msg tea.Msg) (keybindingModel, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	m.refused = ""
	switch {
	case key.String() == "esc":
		m.cancelled = true
		m.done = true
	case key.String() == "enter" && m.confirming:
		m.result = m.captured
		m.done = true
	default:
		if binding, ok := keybinding.KeyMsgToZsh(key.Key()); ok {
			m.captured = binding
			m.refused = keybinding.Reserved(binding)
			m.confirming = m.refused == ""
		}
	}
	return m, nil
}

func (m keybindingModel) View(w int) string {
	s := m.styles.look
	p := look.Panel{Title: "Shell keybinding"}
	if m.confirming {
		p.Body = append([]string{s.Bold.Render(keybinding.Label(m.captured))}, s.Prose(reloadHint(), w)...)
		p.Hints = []string{"enter", "save", "any other key", "try again"}
	} else {
		p.Sub = "Now " + keybinding.Label(m.current)
		p.Body = []string{s.Accent.Render("Press a key…")}
		if m.refused != "" {
			p.Body = append(p.Body, "", s.State(look.Failed, m.refused, ""))
		}
	}
	return s.Panel(p, w)
}

// reloadHint says when a new binding applies, with the command that applies
// it now in the user's shell when termwise has an integration for it.
func reloadHint() string {
	const hint = "Takes effect in new terminals"
	switch shell := filepath.Base(os.Getenv("SHELL")); shell {
	case "zsh", "bash":
		return hint + `, or run: eval "$(termwise init ` + shell + `)"`
	case "fish":
		return hint + ", or run: termwise init fish | source"
	}
	return hint
}
