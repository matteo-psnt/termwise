package agentui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/catalog"
	"github.com/matteo-psnt/termwise/internal/config"
)

func effortArgOptions(m Model) []string {
	return config.AcceptedEffort(m.active.provider, m.active.id)
}

func runEffort(m Model, args []string) (tea.Model, tea.Cmd) {
	if md, ok := catalog.Lookup(m.active.provider, m.active.id); !ok || !md.CanThink() {
		name := m.modelShortName()
		m.appendThreadEntries(ErrorEntry{
			Content: "Reasoning effort isn't supported by " + name + " — pick a thinking-capable model with /model.",
		})
		m.refreshViewport()
		return m, nil
	}
	if len(args) == 0 {
		p := newSlashPicker("/effort", "Effort", m.modelShortName(), simpleOptions(effortArgOptions(m)), m.effectiveEffort())
		p.slider = true
		p.session = true
		return m.openSlashPicker(p)
	}
	level := normalizeEffort(args[0])
	if valid := effortArgOptions(m); !slices.Contains(valid, level) {
		m.appendThreadEntries(ErrorEntry{Content: "Unknown effort level '" + args[0] + "' — valid: " + strings.Join(valid, ", ")})
		m.refreshViewport()
		return m, nil
	}
	m = previewEffort(m, level)
	saved := m.saveConfig(func(cfg *config.FileConfig) {
		pc := cfg.Providers[m.active.provider]
		pc.Effort = m.active.effort
		cfg.Providers[m.active.provider] = pc
	})
	if saved {
		m.appendThreadEntries(SystemEntry{Content: "Effort set to " + level + "."})
	}
	m.refreshViewport()
	return m, nil
}

// sessionEffort applies an effort level without saving it.
func sessionEffort(m Model, value string) (tea.Model, tea.Cmd) {
	m = previewEffort(m, value)
	m.appendThreadEntries(SystemEntry{Content: "Effort set to " + value + " for this session."})
	m.refreshViewport()
	return m, nil
}

// previewEffort applies an effort level in memory only. Called by the picker
// on cursor move, and again with the prior value to revert. The default is
// stored as "".
func previewEffort(m Model, value string) Model {
	m.active.effort = value
	if value == config.DefaultEffort {
		m.active.effort = ""
	}
	return m
}

// normalizeEffort also takes "med", as the header abbreviates it.
func normalizeEffort(s string) string {
	s = strings.ToLower(s)
	if s == "med" {
		return "medium"
	}
	return s
}
