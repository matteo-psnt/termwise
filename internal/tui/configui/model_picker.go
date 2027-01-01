package configui

import (
	"cmp"
	"context"
	"fmt"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"

	"github.com/matteo-psnt/termwise/internal/config"
	"github.com/matteo-psnt/termwise/internal/provider"
	"github.com/matteo-psnt/termwise/internal/tui/look"
)

type modelPickerModel struct {
	styles   configStyles
	spin     spinner.Model
	provider string
	pc       config.ProviderConfig
	newKey   string // the provider's key when it is not in the keychain yet
	models   []provider.Model
	cursor   int
	loading  bool
	err      string

	selected  string
	done      bool
	cancelled bool
}

func newModelPicker(provider string, pc config.ProviderConfig, newKey string, styles configStyles) modelPickerModel {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	return modelPickerModel{
		styles:   styles,
		spin:     sp,
		provider: provider,
		pc:       pc,
		newKey:   newKey,
		loading:  true,
	}
}

func (m modelPickerModel) Init() tea.Cmd {
	return tea.Batch(m.spin.Tick, m.fetchCmd())
}

func (m modelPickerModel) Update(msg tea.Msg) (modelPickerModel, tea.Cmd) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

	case editorModelsMsg:
		// A picker closed while loading leaves its request running, and the
		// result would reach whichever picker is open by then.
		if msg.picker != m.spin.ID() {
			return m, nil
		}
		m.loading = false
		if msg.err != nil {
			m.err = msg.err.Error()
			return m, nil
		}
		m.models = msg.models
		m.cursor = 0
		for i, mod := range m.models {
			if mod.ID == m.pc.Model {
				m.cursor = i
				break
			}
		}
		return m, nil

	case tea.KeyMsg:
		n := len(m.models)
		from, to := look.Window(m.cursor, n, listRows)
		switch numberKey(msg.String(), &m.cursor, n, from, to) {
		case "esc", "b":
			m.cancelled = true
			m.done = true
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.models)-1 {
				m.cursor++
			}
		case "enter", " ":
			if !m.loading && m.err == "" && len(m.models) > 0 {
				m.selected = m.models[m.cursor].ID
				m.done = true
			}
		}
	}
	return m, nil
}

func (m modelPickerModel) View(w int) string {
	s := m.styles.look
	p := look.Panel{Title: "Model", Sub: providerDisplay(m.provider)}
	switch {
	case m.loading && len(m.models) == 0:
		p.Body = []string{s.State(look.Busy, "Fetching models…", m.spin.View())}
	case m.err != "":
		p.Body = []string{s.State(look.Failed, ansi.Wrap(m.err, look.Inner(w)-2, ""), "")}
	default:
		from, to := look.Window(m.cursor, len(m.models), listRows)
		items := make([]look.Item, 0, to-from)
		for _, mod := range m.models[from:to] {
			items = append(items, look.Item{Title: cmp.Or(mod.DisplayName, mod.ID), Current: mod.ID == m.pc.Model})
		}
		p.Body = s.List(items, m.cursor-from, from, len(m.models))
	}
	return s.Panel(p, w)
}

// providerDisplay is a provider's display name, or its id when unknown.
func providerDisplay(name string) string {
	if info, ok := provider.Lookup(name); ok && info.DisplayName != "" {
		return info.DisplayName
	}
	return name
}

func (m modelPickerModel) fetchCmd() tea.Cmd {
	picker := m.spin.ID()
	provider := m.provider
	pc := m.pc
	newKey := m.newKey
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		models, err := listModels(ctx, provider, pc, newKey)
		if err != nil {
			return editorModelsMsg{picker: picker, err: fmt.Errorf("listing models: %w", err)}
		}
		return editorModelsMsg{picker: picker, models: models}
	}
}
