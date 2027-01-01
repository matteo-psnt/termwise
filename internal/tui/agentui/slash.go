package agentui

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/matteo-psnt/termwise/internal/cliname"
	"github.com/matteo-psnt/termwise/internal/provider"
	"github.com/matteo-psnt/termwise/internal/tui/look"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/catalog"
	"github.com/matteo-psnt/termwise/internal/config"
	"github.com/matteo-psnt/termwise/internal/theme"
)

// slashCommand describes a single user-visible slash command.
type slashCommand struct {
	Name        string
	Description string
	// ArgOptions returns the valid argument completions for this command,
	// or nil if the command takes no completable arguments.
	ArgOptions func(m Model) []string
	// Run is invoked when the user submits the command. args is the
	// whitespace-split tokens after the command name (possibly empty).
	Run func(m Model, args []string) (tea.Model, tea.Cmd)
	// Preview applies a candidate value as in-memory state only. It is
	// called by the slash picker on every cursor move so the user sees the
	// effect live, and again with the original value on cancel to revert.
	// nil means the command has no live-preview behavior.
	Preview func(m Model, value string) Model
	// Session applies a picked value to this session only, without saving
	// it. nil means the command's picker doesn't offer s.
	Session func(m Model, value string) (tea.Model, tea.Cmd)
}

// slashCommands is the registry of built-in slash commands, in dropdown order.
// Populated in init() to break the cycle between runHelp and slashCommands.
var slashCommands []slashCommand

func init() {
	slashCommands = []slashCommand{
		{
			Name:        "/effort",
			Description: "set reasoning effort",
			ArgOptions:  effortArgOptions,
			Run:         runEffort,
			Preview:     previewEffort,
			Session:     sessionEffort,
		},
		{
			Name:        "/model",
			Description: "switch active model",
			ArgOptions:  modelArgOptions,
			Run:         runModel,
			Preview:     previewModel,
			Session:     sessionModel,
		},
		{
			Name:        "/theme",
			Description: "switch color theme",
			ArgOptions:  themeArgOptions,
			Run:         runTheme,
			Preview:     previewTheme,
		},
		{
			Name:        "/config",
			Description: "edit settings",
			Run:         runConfig,
		},
		{
			Name:        "/clear",
			Description: "clear conversation",
			Run:         runClear,
		},
		{
			Name:        "/help",
			Description: "list slash commands",
			Run:         runHelp,
		},
	}
}

// findSlashCommand returns the command with the given name, or nil.
func findSlashCommand(name string) *slashCommand {
	for i := range slashCommands {
		if slashCommands[i].Name == name {
			return &slashCommands[i]
		}
	}
	return nil
}

// slashMatch is one row in the slash-command dropdown. Description is empty
// for arg matches.
type slashMatch struct {
	Label       string
	Description string
	// Completion is the suffix to append to the current input value to fill
	// in the highlighted match (used for inline ghost text).
	Completion string
}

// computeSlashMatches returns the dropdown matches for the given input value.
// Returns nil when the value does not start with "/" or when there are no
// matches. The boolean `argMode` reports whether we're completing arg tokens
// (as opposed to the command name).
func computeSlashMatches(m Model, value string) (matches []slashMatch, argMode bool) {
	if !strings.HasPrefix(value, "/") {
		return nil, false
	}
	if name, argPrefix, ok := strings.Cut(value, " "); ok {
		cmd := findSlashCommand(name)
		if cmd == nil || cmd.ArgOptions == nil {
			return nil, true
		}
		for _, opt := range cmd.ArgOptions(m) {
			if strings.HasPrefix(opt, argPrefix) {
				matches = append(matches, slashMatch{
					Label:      opt,
					Completion: opt[len(argPrefix):],
				})
			}
		}
		return matches, true
	}
	for _, c := range slashCommands {
		if strings.HasPrefix(c.Name, value) {
			matches = append(matches, slashMatch{
				Label:       c.Name,
				Description: c.Description,
				Completion:  c.Name[len(value):],
			})
		}
	}
	return matches, false
}

// dispatchSlashCommand parses `text` and runs the matching command.
// Unknown commands fall back to sending `text` as a normal message.
func (m Model) dispatchSlashCommand(text string) (tea.Model, tea.Cmd) {
	parts := strings.Fields(text)
	if len(parts) == 0 {
		return m.submitMessage(text)
	}
	cmd := findSlashCommand(parts[0])
	if cmd == nil {
		return m.submitMessage(text)
	}
	m.userScrolled = false
	m.vp.GotoBottom()
	m.appendThreadEntries(UserEntry{Content: text})
	return cmd.Run(m, parts[1:])
}

// --- /theme ----------------------------------------------------------------

func themeArgOptions(_ Model) []string { return theme.Names() }

// themeOptions lists the themes with their colours as swatches.
func themeOptions(s look.Styles) []slashOption {
	all := theme.All()
	out := make([]slashOption, 0, len(all))
	for _, p := range all {
		out = append(out, slashOption{Label: p.Label, Value: p.Name, Swatch: s.Swatches(p)})
	}
	return out
}

// runTheme opens the theme picker, or applies a named theme directly.
//
// Theme is the most visible setting there is, and it sits behind /config
// alongside everything else — so people reach for /theme, which used to fall
// through to the model as an ordinary prompt.
func runTheme(m Model, args []string) (tea.Model, tea.Cmd) {
	if len(args) == 0 {
		p := newSlashPicker("/theme", "Theme", "", themeOptions(m.renderer.look), m.themeName)
		p.filterable = true
		return m.openSlashPicker(p)
	}
	name := theme.Normalize(args[0])
	if !theme.IsValid(name) {
		m.appendThreadEntries(ErrorEntry{
			Content: "Unknown theme '" + args[0] + "' — valid: " + strings.Join(theme.Names(), ", "),
		})
		m.refreshViewport()
		return m, nil
	}
	m = previewTheme(m, name)
	if def, ok := config.FindSetting("theme"); ok {
		m.persistConfigValue(def, name)
	}
	m.appendThreadEntries(SystemEntry{Content: "Theme set to " + name + "."})
	m.refreshViewport()
	return m, nil
}

// previewTheme applies a theme in memory only, so moving the picker cursor
// repaints the whole interface live and cancelling puts the old one back.
func previewTheme(m Model, value string) Model {
	if name := theme.Normalize(value); theme.IsValid(name) {
		m.applyTheme(name)
	}
	return m
}

// --- /effort ---------------------------------------------------------------

func effortArgOptions(_ Model) []string {
	return []string{"low", "medium", "high"}
}

func runEffort(m Model, args []string) (tea.Model, tea.Cmd) {
	if md, ok := catalog.Lookup(m.providerName, m.modelID); !ok || !md.CanThink() {
		name := m.modelShortName()
		m.appendThreadEntries(ErrorEntry{
			Content: "Reasoning effort isn't supported by " + name + " — pick a thinking-capable model with /model.",
		})
		m.refreshViewport()
		return m, nil
	}
	if len(args) == 0 {
		p := newSlashPicker("/effort", "Effort", m.modelShortName(), simpleOptions(effortArgOptions(m)), cmp.Or(m.effort, config.DefaultEffort))
		p.slider = true
		p.session = true
		return m.openSlashPicker(p)
	}
	level := normalizeEffortInput(args[0])
	if level == "" {
		m.appendThreadEntries(ErrorEntry{Content: "Unknown effort level '" + args[0] + "' — valid: low, med, high"})
		m.refreshViewport()
		return m, nil
	}
	m = previewEffort(m, level)
	if m.cfgPath != "" {
		cfg, exists, err := config.LoadConfig(m.cfgPath)
		if err == nil && exists {
			pc := cfg.Providers[m.providerName]
			pc.Effort = m.effort
			cfg.Providers[m.providerName] = pc
			_ = config.SaveConfig(m.cfgPath, cfg)
		}
	}
	m.appendThreadEntries(SystemEntry{Content: "Effort set to " + level + "."})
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
// on cursor move, and again with the prior value on cancel to revert. An empty
// or unrecognized value is treated as the default (stored as "").
func previewEffort(m Model, value string) Model {
	if md, ok := catalog.Lookup(m.providerName, m.modelID); !ok || !md.CanThink() {
		return m
	}
	level := normalizeEffortInput(value)
	stored := level
	if level == config.DefaultEffort {
		stored = ""
	}
	m.effort = stored
	return m
}

func normalizeEffortInput(s string) string {
	switch strings.ToLower(s) {
	case "low":
		return "low"
	case "med", "medium":
		return "medium"
	case "high":
		return "high"
	}
	return ""
}

// --- /model ----------------------------------------------------------------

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
	cfg, exists, err := config.LoadConfig(m.cfgPath)
	if err != nil || !exists || len(cfg.Providers) == 0 {
		return nil
	}

	providerOrder := make([]string, 0, len(cfg.Providers))
	if _, ok := cfg.Providers[m.providerName]; ok {
		providerOrder = append(providerOrder, m.providerName)
	}
	others := make([]string, 0, len(cfg.Providers))
	for p := range cfg.Providers {
		if p != m.providerName {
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
		current := modelOptionFor(m.providerName, m.modelID)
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
		_ = config.AddRecentModel(config.RecentModelsPath(m.cfgPath), modelOptionFor(m.providerName, m.modelID))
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
	md, ok := catalog.Lookup(providerName, modelID)
	if !ok {
		return m
	}
	m.providerName = providerName
	m.modelID = modelID
	m.contextWindow = 32_000
	if md.ContextWindow > 0 {
		m.contextWindow = md.ContextWindow
	}
	return m
}

// --- /config ---------------------------------------------------------------

func runConfig(m Model, _ []string) (tea.Model, tea.Cmd) {
	return m.openConfigEditor(), nil
}

// --- /clear ----------------------------------------------------------------

func runClear(m Model, _ []string) (tea.Model, tea.Cmd) {
	m.thread = nil
	m.session.SetHistory(nil)
	m.stdin = ""
	m.contextTokens = 0
	m.histIdx = -1
	m.histDraft = ""
	m.clearSuggestion()
	m.clearShellCommand()
	if m.sessionStore != nil && m.sessionID != "" {
		_ = m.sessionStore.Delete(m.sessionID)
	}
	m.refreshViewport()
	return m, nil
}

// --- /help -----------------------------------------------------------------

func runHelp(m Model, _ []string) (tea.Model, tea.Cmd) {
	width := 0
	for _, c := range slashCommands {
		if w := len(c.Name); w > width {
			width = w
		}
	}

	var b strings.Builder
	b.WriteString("Slash commands:\n")
	for i, c := range slashCommands {
		b.WriteString("  " + c.Name + strings.Repeat(" ", width-len(c.Name)+2) + c.Description)
		if i < len(slashCommands)-1 {
			b.WriteString("\n")
		}
	}
	m.appendThreadEntries(SystemEntry{Content: b.String()})
	m.refreshViewport()
	return m, nil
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
	cfg, exists, err := config.LoadConfig(cfgPath)
	if err != nil || !exists {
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
