package configui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/keybinding"
	"github.com/matteo-psnt/termwise/internal/tui/look"
)

type keybindingModel struct {
	styles     configStyles
	current    string // displayed before capture
	captured   string
	confirming bool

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
	if m.confirming {
		switch key.String() {
		case "esc":
			m.cancelled = true
			m.done = true
		case "enter":
			m.result = m.captured
			m.done = true
		default:
			if binding, ok := keybinding.KeyMsgToZsh(key.Key()); ok {
				m.captured = binding
			}
		}
		return m, nil
	}
	switch key.String() {
	case "esc":
		m.cancelled = true
		m.done = true
	default:
		if binding, ok := keybinding.KeyMsgToZsh(key.Key()); ok {
			m.captured = binding
			m.confirming = true
		}
	}
	return m, nil
}

func (m keybindingModel) View() string {
	s := m.styles.look
	p := look.Panel{Title: "Shell keybinding"}
	if m.confirming {
		p.Body = []string{
			s.Bold.Render(keybinding.Label(m.captured)),
			s.Faint.Render(`Takes effect in new terminals, or run: eval "$(termwise init zsh)"`),
		}
		p.Hints = []string{"enter", "save", "any other key", "try again"}
	} else {
		p.Sub = "Now " + keybinding.Label(m.current)
		p.Body = []string{s.Accent.Render("Press a key…")}
	}
	return s.Panel(p, panelWidth)
}
