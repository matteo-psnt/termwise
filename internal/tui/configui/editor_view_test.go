package configui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/matteo-psnt/termwise/internal/config"
)

// Text that wraps must wrap at the terminal's width, not be cut there.
func TestTextWrapsToTheTerminal(t *testing.T) {
	useFakeProvider(t, "k")
	const long = "listing models: the provider rejected the API key it was given (401 unauthorized), check the key and then try it again"
	for _, width := range []int{70, 80, 200} {
		check := func(screen string, v tea.View) {
			t.Helper()
			for l := range strings.Lines(ansi.Strip(v.Content)) {
				l = strings.TrimSuffix(l, "\n")
				if strings.HasSuffix(l, "…") || ansi.StringWidth(l) > width {
					t.Errorf("%s at %d columns: %q", screen, width, l)
				}
			}
		}
		m := send(fakeEditor(t, config.ProviderConfig{Model: "m"}), tea.WindowSizeMsg{Width: width, Height: 50})
		for i, r := range m.rows {
			if r.kind == rowSetting {
				m.cursor = i
				check("settings", m.View())
			}
		}
		ae := fakeAuthEditor(config.ProviderConfig{}, "env", "")
		ae.inputErr = long
		m.authEditor = &ae
		check("auth", m.View())

		w := newWizardModel(true, "default")
		w.step, w.errMsg = wizErr, long
		m.authEditor, m.addWizard = nil, &w
		check("add provider", m.View())
		w.width = width
		check("wizard", w.View())
	}
}
