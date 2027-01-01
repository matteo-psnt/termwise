package configui

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"

	"github.com/matteo-psnt/termwise/internal/config"
	providerpkg "github.com/matteo-psnt/termwise/internal/provider"
	"github.com/matteo-psnt/termwise/internal/tui/list"
	"github.com/matteo-psnt/termwise/internal/tui/look"
)

type authStep int

const (
	authStepPickMethod authStep = iota
	authStepEnterValue
	authStepVerify
)

type authEditorModel struct {
	styles   configStyles
	spin     spinner.Model
	provider string
	existing config.ProviderConfig

	step    authStep
	methods list.List
	method  string

	// value entry
	input    textinput.Model
	label    string
	hint     string
	fallback string
	inputErr string

	// result
	result    config.ProviderConfig
	newKey    string // the accepted API key, for the editor to store
	done      bool
	cancelled bool
}

func newAuthEditor(provider string, pc config.ProviderConfig, styles configStyles) authEditorModel {
	sp := spinner.New()
	sp.Spinner = spinner.Dot

	ti := newValueInput()

	cur := cmp.Or(pc.Auth, "env")
	at := slices.IndexFunc(authMethods, func(am authMethod) bool { return am.id == cur })

	m := authEditorModel{
		styles:   styles,
		spin:     sp,
		input:    ti,
		provider: provider,
		existing: pc,
		methods:  list.List{At: max(at, 0)},
	}

	// Providers without auth credentials skip the method picker and go
	// straight to URL entry.
	if providerpkg.HasNoAuth(provider) {
		m.method = "env"
		m.setupInput()
		m.step = authStepEnterValue
	} else {
		m.step = authStepPickMethod
	}
	return m
}

func (m authEditorModel) Init() tea.Cmd {
	if m.step == authStepEnterValue {
		return textinput.Blink
	}
	return nil
}

func (m authEditorModel) Update(msg tea.Msg) (authEditorModel, tea.Cmd) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

	case editorAuthMsg:
		if m.step != authStepVerify {
			return m, nil
		}
		if !msg.ok {
			m.inputErr = msg.err.Error()
			m.input.Focus()
			m.step = authStepEnterValue
			return m, textinput.Blink
		}
		m.result = m.buildResult()
		m.newKey = typedKey(m.method, m.input.Value())
		m.done = true
		return m, nil

	case tea.KeyPressMsg:
		switch m.step {
		case authStepPickMethod:
			return m.handlePickMethod(msg)
		case authStepEnterValue:
			return m.handleEnterValue(msg)
		}
	}

	if m.step == authStepEnterValue {
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m authEditorModel) handlePickMethod(msg tea.KeyPressMsg) (authEditorModel, tea.Cmd) {
	switch m.methods.Key(msg, authMethodNames()) {
	case list.Back:
		m.cancelled = true
		m.done = true
	case list.Choose:
		m.method = authMethods[m.methods.At].id
		m.setupInput()
		// Switching to a variable that is already set leaves nothing to type.
		// The method in use always opens its value, the only way to change it.
		if m.method == "env" && cmp.Or(m.existing.Auth, "env") != "env" && envVarDetected(m.provider) {
			m.input.Blur()
			m.step = authStepVerify
			return m, tea.Batch(m.spin.Tick, m.verifyCmd())
		}
		m.step = authStepEnterValue
		return m, textinput.Blink
	}
	return m, nil
}

func (m authEditorModel) handleEnterValue(msg tea.KeyPressMsg) (authEditorModel, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.input.Blur()
		m.inputErr = ""
		if providerpkg.HasNoAuth(m.provider) {
			m.cancelled = true
			m.done = true
		} else {
			m.step = authStepPickMethod
		}
	case "enter":
		val := strings.TrimSpace(m.input.Value())
		if val == "" && m.fallback == "" {
			m.inputErr = "value cannot be empty"
			return m, nil
		}
		m.input.Blur()
		m.inputErr = ""
		m.step = authStepVerify
		return m, tea.Batch(m.spin.Tick, m.verifyCmd())
	default:
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
	return m, nil
}

// setupInput populates the textinput from buildAuthInputConfig and restores
// any existing configured value.
func (m *authEditorModel) setupInput() {
	cfg := buildAuthInputConfig(m.provider, m.method)
	m.label = cfg.Label
	m.hint = cfg.Hint
	m.fallback = cfg.Fallback
	m.input.Placeholder = cfg.Placeholder
	m.input.EchoMode = cfg.EchoMode

	switch {
	case providerpkg.HasNoAuth(m.provider):
		m.input.SetValue(m.existing.BaseURL)
	case m.method == "env":
		m.input.SetValue(m.existing.EnvVar)
	case m.method == "cmd":
		m.input.SetValue(m.existing.APIKeyCmd)
	default:
		m.input.SetValue("")
	}
	m.inputErr = ""
	m.input.Focus()
}

// buildResult applies the current input to the provider's existing config.
func (m authEditorModel) buildResult() config.ProviderConfig {
	return buildProviderConfigFromAuthInput(m.existing, m.provider, m.method, m.input.Value(), m.fallback)
}

func (m authEditorModel) verifyCmd() tea.Cmd {
	provider := m.provider
	newKey := typedKey(m.method, m.input.Value())
	pc := m.buildResult()

	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, err := checkAuth(ctx, provider, pc, newKey)
		return editorAuthMsg{providerName: provider, ok: err == nil, err: err}
	}
}

func (m authEditorModel) View(w int) string {
	switch m.step {
	case authStepPickMethod:
		return m.viewPickMethod(w)
	case authStepEnterValue:
		return m.viewEnterValue(w)
	case authStepVerify:
		return m.viewVerify(w)
	}
	return ""
}

func (m authEditorModel) viewPickMethod(w int) string {
	s := m.styles.look
	cur := cmp.Or(m.existing.Auth, "env")
	body := m.methods.View(s, authMethodNames(), func(i int) look.Item {
		return look.Item{Title: authMethods[i].label, Current: authMethods[i].id == cur}
	})
	return s.Panel(look.Panel{Title: "Auth", Sub: providerDisplay(m.provider), Body: body}, w)
}

func (m authEditorModel) viewEnterValue(w int) string {
	s := m.styles.look
	body := s.Field(m.label, m.input.View(), true, look.Inner(w))
	if m.inputErr != "" {
		body = append(body, "", s.State(look.Failed, ansi.Wrap(m.inputErr, look.Inner(w)-2, ""), ""))
	}
	return s.Panel(look.Panel{Title: "Auth", Sub: m.hint, Body: body, Hints: []string{"enter", "check and save"}}, w)
}

func (m authEditorModel) viewVerify(w int) string {
	s := m.styles.look
	return s.Panel(look.Panel{Title: "Auth", Body: []string{s.State(look.Busy, "Checking with "+providerDisplay(m.provider)+"…", m.spin.View())}}, w)
}
