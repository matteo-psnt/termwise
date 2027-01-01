package agentui

import (
	"cmp"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/matteo-psnt/termwise/internal/cliname"
	"github.com/matteo-psnt/termwise/internal/provider"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/catalog"
	"github.com/matteo-psnt/termwise/internal/config"
)

// modelOptionFor returns the canonical /model arg for a given provider+model,
// formatted as "provider/modelID".
func modelOptionFor(providerName, modelID string) string {
	return providerName + "/" + modelID
}

// configuredModelOptions returns one slashOption per (provider, model) pair
// across all configured providers. Label is the human model name, Detail is
// the provider name, Value is the canonical "provider/modelID" string. Returns
// nil when no config is available or no providers are configured. The first
// option for the currently active provider is sorted to the top to make
// switching within a provider one keystroke.
func configuredModelOptions(m Model) []slashOption {
	if m.cfgPath == "" {
		return nil
	}
	cfg, _, err := config.LoadEffective(m.cfgPath)
	if err != nil {
		return nil
	}

	providerOrder := make([]string, 0, len(cfg.Providers))
	if _, ok := cfg.Providers[m.active.provider]; ok {
		providerOrder = append(providerOrder, m.active.provider)
	}
	others := make([]string, 0, len(cfg.Providers))
	for p := range cfg.Providers {
		if p != m.active.provider {
			others = append(others, p)
		}
	}
	sort.Strings(others)
	providerOrder = append(providerOrder, others...)

	var out []slashOption
	for _, p := range providerOrder {
		if live, ok := m.liveModels[p]; ok {
			for _, md := range live {
				out = append(out, slashOption{Label: cmp.Or(md.DisplayName, md.ID), Badge: providerDisplay(p), Value: modelOptionFor(p, md.ID)})
			}
			continue
		}
		for _, md := range catalog.Models(p) {
			label := md.Name
			if label == "" {
				label = md.ID
			}
			out = append(out, slashOption{
				Label: label,
				Badge: providerDisplay(p),
				Value: modelOptionFor(p, md.ID),
			})
		}
	}
	return out
}

func modelArgOptions(m Model) []string {
	opts := configuredModelOptions(m)
	if len(opts) == 0 {
		return nil
	}
	out := make([]string, len(opts))
	for i, opt := range opts {
		out[i] = opt.Value
	}
	return out
}

func runModel(m Model, args []string) (tea.Model, tea.Cmd) {
	if len(args) == 0 {
		opts := configuredModelOptions(m)
		if len(opts) == 0 {
			m.appendThreadEntries(ErrorEntry{Content: fmt.Sprintf("No providers configured — run `%s config` to add one.", cliname.Name())})
			m.refreshViewport()
			return m, nil
		}
		current := modelOptionFor(m.active.provider, m.active.id)
		p := newSlashPicker("/model", "Model", "", recentModelOptions(m, opts, current), current)
		p.more = opts
		p.session = true
		return m.openSlashPicker(p)
	}
	providerName, modelID, ok := strings.Cut(args[0], "/")
	if !ok || providerName == "" || modelID == "" {
		m.appendThreadEntries(ErrorEntry{Content: "Usage: /model provider/model-id (e.g. anthropic/claude-sonnet-4-5)"})
		m.refreshViewport()
		return m, nil
	}
	if _, ok := catalog.Lookup(providerName, modelID); !ok {
		m.appendThreadEntries(ErrorEntry{Content: "Unknown model '" + args[0] + "'"})
		m.refreshViewport()
		return m, nil
	}
	if err := m.applyModel(providerName, modelID); err != nil {
		m.appendThreadEntries(ErrorEntry{Content: err.Error()})
		m.refreshViewport()
		return m, nil
	}
	m.persistActiveModel()
	m.recordRecentModel()
	m.refreshViewport()
	return m, nil
}

// sessionModel switches model for this session without saving it as the
// default.
func sessionModel(m Model, value string) (tea.Model, tea.Cmd) {
	providerName, modelID, _ := strings.Cut(value, "/")
	if err := m.applyModel(providerName, modelID); err != nil {
		m.appendThreadEntries(ErrorEntry{Content: err.Error()})
		m.refreshViewport()
		return m, nil
	}
	m.recordRecentModel()
	m.appendThreadEntries(SystemEntry{Content: "Using " + m.modelShortName() + " for this session."})
	m.refreshViewport()
	return m, nil
}

// recordRecentModel puts the active model at the front of the recently used
// list that /model shows first.
func (m Model) recordRecentModel() {
	if m.cfgPath != "" {
		_ = config.AddRecentModel(config.RecentModelsPath(m.cfgPath), modelOptionFor(m.active.provider, m.active.id))
	}
}

// recentModelOptions is /model's short list: the recently used models that
// are still configured, with the current one first, each described by its
// provider, context window and price.
func recentModelOptions(m Model, all []slashOption, current string) []slashOption {
	var keys []string
	if m.cfgPath != "" {
		keys = config.LoadRecentModels(config.RecentModelsPath(m.cfgPath))
	}
	if !slices.Contains(keys, current) {
		keys = append([]string{current}, keys...)
	}
	var out []slashOption
	for _, k := range keys {
		i := slices.IndexFunc(all, func(o slashOption) bool { return o.Value == k })
		if i < 0 {
			continue
		}
		opt := all[i]
		opt.Badge = ""
		opt.Detail = modelDetail(k)
		out = append(out, opt)
	}
	return out
}

// modelDetail describes a "provider/model" as "Provider · 200K context ·
// $3/$15", leaving out what the catalog doesn't know.
func modelDetail(key string) string {
	p, id, _ := strings.Cut(key, "/")
	parts := []string{providerDisplay(p)}
	if md, ok := catalog.Lookup(p, id); ok {
		if md.ContextWindow > 0 {
			parts = append(parts, tokensLabel(md.ContextWindow)+" context")
		}
		if md.Pricing.Input > 0 || md.Pricing.Output > 0 {
			parts = append(parts, "$"+priceLabel(md.Pricing.Input)+"/$"+priceLabel(md.Pricing.Output))
		}
	}
	return strings.Join(parts, " · ")
}

func providerDisplay(name string) string {
	if info, ok := provider.Lookup(name); ok && info.DisplayName != "" {
		return info.DisplayName
	}
	return name
}

// tokensLabel renders a context window as "1M" or "200K".
func tokensLabel(n int) string {
	if n >= 1_000_000 {
		return strings.TrimSuffix(strconv.FormatFloat(float64(n)/1_000_000, 'f', 1, 64), ".0") + "M"
	}
	return strconv.Itoa(n/1000) + "K"
}

// priceLabel renders dollars per million tokens: "3", "0.10".
func priceLabel(v float64) string {
	return strings.TrimSuffix(strconv.FormatFloat(v, 'f', 2, 64), ".00")
}

// previewModel updates the displayed provider+model in memory only. The actual
// provider client is not rebuilt — that happens on submit via runModel → applyModel —
// keeping cursor-move latency off the LoadConfig/ResolveAuth/NewClient hot path.
// Errors fall through silently; runModel re-validates on submit.
func previewModel(m Model, value string) Model {
	providerName, modelID, ok := strings.Cut(value, "/")
	if !ok || providerName == "" || modelID == "" {
		return m
	}
	m.active.provider = providerName
	m.active.id = modelID
	m.active.contextWindow = contextWindowFor(providerName, modelID)
	return m
}
