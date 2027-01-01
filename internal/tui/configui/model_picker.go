package configui

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"

	"github.com/matteo-psnt/termwise/internal/config"
	"github.com/matteo-psnt/termwise/internal/provider"
	"github.com/matteo-psnt/termwise/internal/tui/list"
	"github.com/matteo-psnt/termwise/internal/tui/look"
)

type modelPickerModel struct {
	styles   configStyles
	spin     spinner.Model
	provider string
	pc       config.ProviderConfig
	newKey   string // the provider's key when it is not in the keychain yet
	models   []provider.Model
	list     list.List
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
		m.list = modelList(m.models, m.pc.Model)
		return m, nil

	case tea.KeyPressMsg:
		switch m.list.Key(msg, modelNames(m.models)) {
		case list.Back:
			m.cancelled = true
			m.done = true
		case list.Choose:
			m.selected = m.models[m.list.At].ID
			m.done = true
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
		p.Body = viewModels(s, m.list, m.models, m.pc.Model)
		p.Hints = m.list.Hints(modelNames(m.models))
	}
	return s.Panel(p, w)
}

// modelList is the list of models with the cursor on the one with id.
func modelList(models []provider.Model, id string) list.List {
	at := slices.IndexFunc(models, func(m provider.Model) bool { return m.ID == id })
	return list.List{At: max(at, 0), Height: listRows}
}

func modelNames(models []provider.Model) []string {
	out := make([]string, len(models))
	for i, m := range models {
		out[i] = cmp.Or(m.DisplayName, m.ID)
	}
	return out
}

// viewModels draws the models, marking the one with the id current.
func viewModels(s look.Styles, l list.List, models []provider.Model, current string) []string {
	names := modelNames(models)
	return l.View(s, names, func(i int) look.Item {
		return look.Item{Title: names[i], Current: models[i].ID == current}
	})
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
