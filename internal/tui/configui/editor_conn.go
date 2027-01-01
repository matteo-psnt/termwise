package configui

import (
	"context"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"
)

func (m *editorModel) resetConnectivity() {
	m.connChecked = false
	m.connOK = false
	m.connErr = ""
	m.connCheck++
}

func (m editorModel) checkConnectivityCmd() tea.Cmd {
	check := m.connCheck
	providerName := m.cfg.SelectedProvider
	pc, ok := m.cfg.Providers[providerName]
	if !ok {
		return func() tea.Msg {
			return editorConnMsg{check: check, err: fmt.Errorf("provider not configured")}
		}
	}
	newKey := m.newKeys[providerName]
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		models, err := listModels(ctx, providerName, pc, newKey)
		if err == nil && len(models) == 0 {
			err = fmt.Errorf("no models returned by %s", providerName)
		}
		return editorConnMsg{check: check, ok: err == nil, err: err}
	}
}

func (m editorModel) connIndicator() string {
	if !m.connChecked {
		return m.styles.look.Accent.Render(m.spin.View())
	}
	if m.connOK {
		return m.styles.look.Success.Render("●")
	}
	return m.styles.look.Error.Render("●")
}
