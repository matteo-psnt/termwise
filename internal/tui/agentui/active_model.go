package agentui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/matteo-psnt/termwise/internal/cliname"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/catalog"
	"github.com/matteo-psnt/termwise/internal/config"
	"github.com/matteo-psnt/termwise/internal/history"
	"github.com/matteo-psnt/termwise/internal/provider"
)

// resumeModel switches to the provider and model a resumed session used, in
// memory only: the default for new sessions stays as configured. When that
// model cannot be set up any more, the current one stays and the thread
// says so.
func (m *Model) resumeModel(s *history.Session) {
	if s == nil || s.ProviderName == "" || s.ModelID == "" {
		return
	}
	if s.ProviderName == m.providerName && s.ModelID == m.modelID {
		return
	}
	if err := m.applyModel(s.ProviderName, s.ModelID); err != nil {
		m.thread = append(m.thread, SystemEntry{Content: fmt.Sprintf(
			"This conversation used %s, which isn't set up now; continuing on %s.", s.ModelID, m.modelID)})
	}
}

// applyModel swaps the active provider client to the given provider+model
// in memory only. Existing conversation messages are preserved. Use this for
// live preview while a picker is open; pair with persistActiveModel to write
// the selection to disk on commit.
func (m *Model) applyModel(providerName, modelID string) error {
	if m.cfgPath == "" {
		return fmt.Errorf("no config path available to resolve auth for %q", providerName)
	}
	cfg, _, err := config.LoadEffective(m.cfgPath)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}
	pc, ok := cfg.Providers[providerName]
	if !ok {
		return fmt.Errorf("provider %q has no config block — run `%s config` to add it", providerName, cliname.Name())
	}
	auth, err := config.ResolveAuth(providerName, pc)
	if err != nil {
		return fmt.Errorf("resolving auth for %q: %w", providerName, err)
	}
	model, err := config.NewModelFromResolved(config.ResolvedConfig{
		ProviderName: providerName,
		Model:        modelID,
		APIKey:       auth.APIKey,
		BaseURL:      auth.BaseURL,
	})
	if err != nil {
		return fmt.Errorf("building model: %w", err)
	}

	m.model = model
	m.providerName = providerName
	m.modelID = modelID
	m.effort = pc.Effort
	m.contextWindow = contextWindowFor(providerName, modelID)
	return nil
}

// contextWindowFor returns a model's context window, or a cautious guess for
// one the catalog does not know.
func contextWindowFor(providerName, modelID string) int {
	if md, ok := catalog.Lookup(providerName, modelID); ok && md.ContextWindow > 0 {
		return md.ContextWindow
	}
	return 32_000
}

// persistActiveModel writes the currently active provider+model to the config
// file as the selected provider and that provider's default model.
func (m *Model) persistActiveModel() {
	m.saveConfig(func(cfg *config.FileConfig) {
		pc := cfg.Providers[m.providerName]
		pc.Model = m.modelID
		cfg.Providers[m.providerName] = pc
		cfg.SelectedProvider = m.providerName
	})
}

func (m Model) modelShortName() string {
	md, ok := catalog.Lookup(m.providerName, m.modelID)
	if !ok {
		return m.modelID
	}
	return strings.TrimPrefix(md.Name, "Claude ")
}

// liveModelsMsg carries a login-only provider's model list, which depends on
// the signed-in account and so is not in the catalog.
type liveModelsMsg struct {
	provider string
	models   []provider.Model
}

// fetchLiveModels asks each configured login-only provider (ChatGPT plan)
// which models the account may use, for /model.
func fetchLiveModels(cfgPath string) tea.Cmd {
	if cfgPath == "" {
		return nil
	}
	cfg, _, err := config.LoadEffective(cfgPath)
	if err != nil {
		return nil
	}
	var cmds []tea.Cmd
	for name, pc := range cfg.Providers {
		info, ok := provider.Lookup(name)
		if !ok || !info.LoginOnly {
			continue
		}
		cmds = append(cmds, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			models, err := config.ListProviderModels(ctx, name, pc)
			if err != nil || len(models) == 0 {
				return nil
			}
			return liveModelsMsg{provider: name, models: models}
		})
	}
	return tea.Batch(cmds...)
}
