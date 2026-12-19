package gallery

import (
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/matteo-psnt/termwise/internal/config"
	"github.com/matteo-psnt/termwise/internal/theme"
)

type screen int

const (
	start screen = iota
	working
	done
)

var screenNames = []string{"Start", "Working", "Done"}

// design is one look across the three screens, each drawn at w×h.
type design struct {
	key, name string
	draw      func(k kit, s screen, w, h int) string
}

type tickMsg time.Time

type model struct {
	k       kit
	w, h    int
	at      int
	screen  screen
	started time.Time
	ind     int // design E's indicator set
}

// Run opens the gallery full screen.
func Run() error {
	dark := lipgloss.HasDarkBackground(os.Stdin, os.Stdout)
	name := theme.DefaultName
	if path, err := config.DefaultConfigPath(); err == nil {
		if cfg, ok, err := config.LoadConfig(path); err == nil && ok && cfg.Settings.Theme != "" {
			name = cfg.Settings.Theme
		}
	}
	m := model{k: newKit(dark, theme.Get(name)), screen: working, started: time.Now(), at: len(designs) - 1}
	_, err := tea.NewProgram(m).Run()
	return err
}

func tick() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (model) Init() tea.Cmd { return tick() }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tickMsg:
		m.k.t = time.Since(m.started)
		return m, tick()
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		case "right", "l":
			m.at = (m.at + 1) % len(designs)
		case "left", "h":
			m.at = (m.at + len(designs) - 1) % len(designs)
		case "1", "2", "3":
			m.screen = screen(msg.String()[0] - '1')
			m.started = time.Now()
		case "i":
			m.ind = (m.ind + 1) % len(indicatorSets)
			m.k.ind = indicatorSets[m.ind]
		case "tab":
			m.screen = (m.screen + 1) % 3
			m.started = time.Now()
		}
	}
	return m, nil
}

func (m model) View() tea.View {
	if m.w == 0 {
		return tea.NewView("")
	}
	d := designs[m.at]
	var tabs []string
	for i, n := range screenNames {
		label := string(rune('1'+i)) + " " + n
		if screen(i) == m.screen {
			label = m.k.bold(label)
		} else {
			label = m.k.faint(label)
		}
		tabs = append(tabs, label)
	}
	name := d.key + " · " + d.name
	if d.key == "E" {
		name += " · marks: " + m.k.ind.name
	}
	caption := m.k.acc(name) + "   " + strings.Join(tabs, "  ") +
		m.k.faint("   ←/→ design · tab screen · i marks · q quit")
	w := min(m.w, 100)
	h := min(m.h-2, 30)
	body := d.draw(m.k, m.screen, w, h)
	v := tea.NewView(caption + "\n" + m.k.rule(min(m.w, 100)) + "\n" + body)
	v.AltScreen = true
	return v
}
