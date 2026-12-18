package configui

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"

	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"

	"github.com/matteo-psnt/termwise/internal/catalog"
	"github.com/matteo-psnt/termwise/internal/config"
	"github.com/matteo-psnt/termwise/internal/provider"
	"github.com/matteo-psnt/termwise/internal/theme"
	"github.com/matteo-psnt/termwise/internal/tui/look"
)

// ---------------------------------------------------------------------------
// Step enum
// ---------------------------------------------------------------------------

type wizardStep int

const (
	wizPickProvider wizardStep = iota
	wizEnterValue
	wizWorking
	wizPickModel
	wizPickTheme
	wizDone
	wizErr
)

// ---------------------------------------------------------------------------
// Model
// ---------------------------------------------------------------------------

type wizardModel struct {
	styles  configStyles
	width   int
	height  int
	spin    spinner.Model
	exclude map[string]bool // providers to hide (already configured)

	step   wizardStep
	cursor int
	// other is set while the "Other providers" list is shown.
	other bool
	// askTheme adds the theme step after the model, on a first run.
	askTheme  bool
	hasDarkBg bool
	themeName string
	// keyMethod is how the chosen provider's field is read; authMethod
	// becomes "env" for one attempt when a set variable is used instead.
	keyMethod string

	// selections
	provider   string // e.g. "anthropic"
	authMethod string // "env", "cmd", "keychain"

	// wizEnterValue input
	enterLabel    string
	enterHint     string
	enterFallback string // used as placeholder when input is empty
	input         textinput.Model

	// wizPickModel
	apiModels []provider.Model
	modelID   string

	// final result — set when saved
	Result *config.FileConfig
	// SignIn is set when the user chose Sign in with ChatGPT, which runs
	// after the TUI closes.
	SignIn bool

	// done is set when the wizard exits (quit or completed) so that an
	// embedding editor model can detect the exit without inspecting tea.Cmd.
	done bool

	// error display
	errMsg  string
	errBack wizardStep
}

func newWizardModel(hasDarkBg bool, themeName string) wizardModel {
	sp := spinner.New()
	sp.Spinner = spinner.Dot

	ti := newValueInput()

	return wizardModel{
		styles:    newStylesForTheme(hasDarkBg, themeName),
		hasDarkBg: hasDarkBg,
		themeName: themeName,
		spin:      sp,
		input:     ti,
		step:      wizPickProvider,
	}
}

// wizardTop are the ways in listed first; the rest are under "Other
// providers".
var wizardTop = []string{chatgptName, "anthropic", "openai"}

const (
	chatgptName = "chatgpt"
	// otherRow stands for the "Other providers" row.
	otherRow = ""
)

// wizardRows returns the provider names to list now: the main ways in plus
// the "Other providers" row, or the other providers. Configured providers
// are left out.
func (m wizardModel) wizardRows() []string {
	rows, _ := m.wizardList()
	return rows
}

// wizardList is wizardRows, also reporting whether it is the other
// providers.
func (m wizardModel) wizardList() ([]string, bool) {
	var top, rest []string
	for _, p := range config.ProviderInfos() {
		if m.exclude[p.Name] {
			continue
		}
		switch {
		case slices.Contains(wizardTop, p.Name):
			top = append(top, p.Name)
		case !p.LoginOnly:
			rest = append(rest, p.Name)
		}
	}
	// With the main ways in all set up, the other providers are the list.
	if m.other || len(top) == 0 {
		return rest, true
	}
	slices.SortFunc(top, func(a, b string) int { return slices.Index(wizardTop, a) - slices.Index(wizardTop, b) })
	if len(rest) > 0 {
		top = append(top, otherRow)
	}
	return top, false
}

// wizardRowText is a row's title and the line under it.
func wizardRowText(name string) (string, string) {
	switch name {
	case chatgptName:
		return "Sign in with ChatGPT", "Uses your Plus or Pro plan"
	case "anthropic":
		return "Anthropic API key", "Claude models"
	case "openai":
		return "OpenAI API key", "GPT models"
	case otherRow:
		return "Other providers", ""
	}
	if provider.HasNoAuth(name) {
		return providerDisplay(name), ""
	}
	return providerDisplay(name) + " API key", ""
}

// ---------------------------------------------------------------------------
// Init
// ---------------------------------------------------------------------------

func (wizardModel) Init() tea.Cmd {
	return nil
}

// ---------------------------------------------------------------------------
// Update
// ---------------------------------------------------------------------------

func (m wizardModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

	case wizModelsMsg:
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			m.errBack = wizEnterValue
			m.step = wizErr
			return m, nil
		}
		m.apiModels = msg.models
		m.cursor = max(slices.IndexFunc(m.apiModels, func(md provider.Model) bool { return md.ID == catalog.DefaultModel(m.provider) }), 0)
		m.step = wizPickModel
		return m, nil

	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}

	// Forward to textinput when in enter step.
	if m.step == wizEnterValue {
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}

	return m, nil
}

func (m wizardModel) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch m.step {
	case wizPickProvider:
		return m.handlePickProviderKey(msg)
	case wizEnterValue:
		return m.handleEnterValueKey(msg)
	case wizPickModel:
		return m.handlePickModelKey(msg)
	case wizPickTheme:
		return m.handlePickThemeKey(msg)
	case wizDone:
		m.done = true
		return m, tea.Quit
	case wizErr:
		return m.handleErrKey(msg)
	}

	return m, nil
}

func (m wizardModel) handlePickProviderKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	rows := m.wizardRows()
	switch numberKey(msg.String(), &m.cursor, len(rows), 0, len(rows)) {
	case "q", "ctrl+c":
		m.done = true
		return m, tea.Quit
	case "esc":
		if m.other {
			m.other = false
			m.cursor = len(m.wizardRows()) - 1
			return m, nil
		}
		m.done = true
		return m, tea.Quit
	case "up", "k":
		m.cursor = max(m.cursor-1, 0)
	case "down", "j":
		m.cursor = min(m.cursor+1, len(rows)-1)
	case "enter":
		if len(rows) == 0 {
			return m, nil
		}
		switch name := rows[m.cursor]; name {
		case otherRow:
			m.other = true
			m.cursor = 0
		case chatgptName:
			m.SignIn = true
			m.done = true
			return m, tea.Quit
		default:
			m.provider = name
			m.cursor = 0
			// Ollama takes a URL; everything else a key for the Keychain,
			// or the environment variable already set.
			m.keyMethod = "keychain"
			if provider.HasNoAuth(name) {
				m.keyMethod = "env"
			}
			m.authMethod = m.keyMethod
			m.setupEnterValue()
			m.step = wizEnterValue
		}
	}
	return m, nil
}

func (m wizardModel) handleEnterValueKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		m.done = true
		return m, tea.Quit
	case "esc":
		m.input.Blur()
		m.cursor = 0
		m.step = wizPickProvider
	case "enter":
		if m.usesDetectedEnv() {
			m.authMethod = "env"
			m.setupEnterValue()
		}
		if strings.TrimSpace(m.input.Value()) == "" && m.enterFallback == "" {
			// Don't submit; leave cursor in the field.
			return m, nil
		}
		m.input.Blur()
		m.step = wizWorking
		return m, tea.Batch(m.spin.Tick, m.fetchModelsCmd())
	default:
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}

	return m, nil
}

func (m wizardModel) handlePickModelKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	n := len(m.apiModels)
	from, to := look.Window(m.cursor, n, listRows)
	switch numberKey(msg.String(), &m.cursor, n, from, to) {
	case "q", "ctrl+c":
		m.done = true
		return m, tea.Quit
	case "b", "esc":
		m.cursor = 0
		m.step = wizEnterValue
		m.backToField()
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(m.apiModels)-1 {
			m.cursor++
		}
	case "enter", " ":
		m.modelID = m.apiModels[m.cursor].ID
		if m.askTheme {
			m.step = wizPickTheme
			m.cursor = themeIndex(m.themeName)
			return m, nil
		}
		m.saveConfig()
		m.step = wizDone
	}

	return m, nil
}

// handlePickThemeKey moves through the themes, showing each on the whole
// screen; enter saves the setup with the one shown.
func (m wizardModel) handlePickThemeKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	all := theme.All()
	n := len(all)
	from, to := look.Window(m.cursor, n, listRows)
	switch numberKey(msg.String(), &m.cursor, n, from, to) {
	case "q", "ctrl+c":
		m.done = true
		return m, tea.Quit
	case "esc":
		m.step = wizPickModel
		m.cursor = max(slices.IndexFunc(m.apiModels, func(md provider.Model) bool { return md.ID == m.modelID }), 0)
		return m, nil
	case "up", "k":
		m.cursor = max(m.cursor-1, 0)
	case "down", "j":
		m.cursor = min(m.cursor+1, n-1)
	case "enter", " ":
		m.saveConfig()
		m.step = wizDone
		return m, nil
	default:
		return m, nil
	}
	m.themeName = all[m.cursor].Name
	m.styles = newStylesForTheme(m.hasDarkBg, m.themeName)
	return m, nil
}

func (m wizardModel) handleErrKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		m.done = true
		return m, tea.Quit
	case "b", "esc":
		m.cursor = 0
		m.step = m.errBack
		if m.step == wizEnterValue {
			m.backToField()
		}
	}

	return m, nil
}

// backToField returns to the value field as the provider first showed it,
// undoing a one-off use of a set variable.
func (m *wizardModel) backToField() {
	if m.authMethod != m.keyMethod {
		m.authMethod = m.keyMethod
		m.setupEnterValue()
	}
	m.input.Focus()
}

// usesDetectedEnv reports whether enter should use the provider's API key
// environment variable: it is set and nothing was typed.
func (m wizardModel) usesDetectedEnv() bool {
	return m.authMethod == "keychain" && m.input.Value() == "" && envVarDetected(m.provider)
}

// setupEnterValue configures the textinput for the current auth method.
func (m *wizardModel) setupEnterValue() {
	cfg := buildAuthInputConfig(m.provider, m.authMethod)
	m.enterLabel = cfg.Label
	m.enterHint = cfg.Hint
	m.enterFallback = cfg.Fallback
	m.input.Placeholder = cfg.Placeholder
	m.input.EchoMode = cfg.EchoMode
	m.input.SetValue("")
	m.input.Focus()
}

// fetchModelsCmd builds the ProviderConfig from wizard state and calls ListModels.
func (m wizardModel) fetchModelsCmd() tea.Cmd {
	provider := m.provider
	authMethod := m.authMethod
	inputVal := m.input.Value()
	fallback := m.enterFallback

	return func() tea.Msg {
		val := inputVal
		if val == "" {
			val = fallback
		}

		pc := buildProviderConfigFromAuthInput(provider, authMethod, val, fallback)
		if authMethod == "keychain" {
			// val is the raw API key — store it in the keychain.
			if err := config.StoreKeychain(provider, val); err != nil {
				return wizModelsMsg{err: fmt.Errorf("keychain write: %w", err)}
			}
			pc = config.ProviderConfig{
				Auth:          "keychain",
				KeychainEntry: config.DefaultKeychainEntry(provider),
			}
		}

		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		models, err := config.ListProviderModels(ctx, provider, pc)
		if err != nil {
			return wizModelsMsg{err: fmt.Errorf("listing models: %w", err)}
		}
		if len(models) == 0 {
			return wizModelsMsg{err: fmt.Errorf("no models returned by %s", provider)}
		}
		return wizModelsMsg{models: models}
	}
}

// saveConfig builds the final config and stores it on m.Result.
func (m *wizardModel) saveConfig() {
	val := m.input.Value()
	if val == "" {
		val = m.enterFallback
	}

	pc := buildProviderConfigFromAuthInput(m.provider, m.authMethod, val, m.enterFallback)
	pc.Model = m.modelID
	if m.authMethod == "keychain" {
		pc = config.ProviderConfig{
			Auth:          "keychain",
			KeychainEntry: config.DefaultKeychainEntry(m.provider),
			Model:         m.modelID,
		}
	}

	cfg := config.FileConfig{
		SelectedProvider: m.provider,
		Providers:        map[string]config.ProviderConfig{m.provider: pc},
	}
	if m.askTheme && m.themeName != theme.DefaultName {
		cfg.Settings.Theme = m.themeName
	}
	m.Result = &cfg
}

// ---------------------------------------------------------------------------
// View
// ---------------------------------------------------------------------------

func (m wizardModel) View() tea.View {
	return page(m.renderInner(), m.width)
}

func (m wizardModel) renderInner() string {
	s := m.styles.look
	var p look.Panel
	switch m.step {
	case wizPickProvider:
		rows, other := m.wizardList()
		p.Title = "Connect a provider"
		if other && len(rows) > 0 {
			p.Title = "Other providers"
		}
		items := make([]look.Item, len(rows))
		for i, name := range rows {
			title, desc := wizardRowText(name)
			items[i] = look.Item{Title: title, Desc: desc}
			if name != otherRow && envVarDetected(name) {
				items[i].Badge = "✓ " + config.DefaultEnvVar(name) + " is set"
			}
		}
		p.Body = s.List(items, m.cursor, 0, len(items))
		if len(rows) == 0 {
			p.Body = []string{s.Faint.Render("Every provider is set up.")}
		}

	case wizEnterValue:
		p.Title, p.Sub = "Connect "+providerDisplay(m.provider), m.enterHint
		if m.authMethod == "keychain" && envVarDetected(m.provider) {
			p.Body = []string{s.State(look.OK, "Found "+config.DefaultEnvVar(m.provider), ""), ""}
		}
		p.Body = append(p.Body, s.Field(m.enterLabel, m.input.View(), true, look.Inner(panelWidth))...)
		p.Hints = []string{"enter", "check and save"}
		if m.usesDetectedEnv() {
			p.Hints = []string{"enter", "use " + config.DefaultEnvVar(m.provider)}
		}

	case wizWorking:
		p.Title = "Connect " + providerDisplay(m.provider)
		p.Body = []string{s.State(look.Busy, "Checking with "+providerDisplay(m.provider)+"…", m.spin.View())}

	case wizPickModel:
		p.Title, p.Sub = "Model", providerDisplay(m.provider)
		from, to := look.Window(m.cursor, len(m.apiModels), listRows)
		items := make([]look.Item, 0, to-from)
		for _, mod := range m.apiModels[from:to] {
			items = append(items, look.Item{Title: cmp.Or(mod.DisplayName, mod.ID)})
		}
		p.Body = s.List(items, m.cursor-from, from, len(m.apiModels))

	case wizPickTheme:
		p.Title = "Theme"
		all := theme.All()
		from, to := look.Window(m.cursor, len(all), listRows)
		items := make([]look.Item, 0, to-from)
		for _, t := range all[from:to] {
			items = append(items, look.Item{Title: t.Label, Swatch: s.Swatches(t)})
		}
		p.Body = s.List(items, m.cursor-from, from, len(all))

	case wizDone:
		p.Title = "Connected"
		p.Body = []string{s.State(look.OK, providerDisplay(m.provider)+" · "+m.modelID, "")}
		p.Hints = []string{"any key", "finish"}

	case wizErr:
		p.Title, p.Danger = "Couldn't connect", true
		p.Body = []string{ansi.Wrap(m.errMsg, look.Inner(panelWidth), "")}
		p.Hints = []string{"esc", "go back"}
	}
	return s.Panel(p, panelWidth)
}
