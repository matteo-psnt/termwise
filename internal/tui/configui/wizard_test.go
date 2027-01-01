package configui

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/provider"
	"github.com/matteo-psnt/termwise/internal/theme"
)

func TestWizardListsMainWaysInThenOther(t *testing.T) {
	m := newWizardModel(true, "default")
	got := m.wizardRows()
	want := []string{chatgptName, "anthropic", "openai", otherRow}
	if !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}

// With the main ways in all set up, the other providers are listed directly
// rather than behind a lone "Other providers" row.
func TestWizardShowsOthersWhenMainOnesAreSetUp(t *testing.T) {
	m := newWizardModel(true, "default")
	m.exclude = map[string]bool{chatgptName: true, "anthropic": true, "openai": true}
	rows, other := m.wizardList()
	if !other || slices.Contains(rows, otherRow) || len(rows) == 0 {
		t.Errorf("rows = %q, other = %v", rows, other)
	}
}

func TestWizardChatGPTHandsOffToSignIn(t *testing.T) {
	m := newWizardModel(true, "default")
	got, _ := m.handlePickProviderKey(tea.KeyPressMsg{Code: '1', Text: "1"})
	if w := got.(wizardModel); !w.SignIn || !w.done {
		t.Errorf("SignIn = %v, done = %v", w.SignIn, w.done)
	}
}

// Using a set variable is a one-off: going back offers the key field again.
func TestWizardBackAfterDetectedEnvAsksForTheKeyAgain(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "x")
	m := newWizardModel(true, "default")
	got, _ := m.handlePickProviderKey(tea.KeyPressMsg{Code: '2', Text: "2"})
	m = got.(wizardModel)
	got, _ = m.handleEnterValueKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = got.(wizardModel)
	if m.authMethod != "env" || m.step != wizWorking {
		t.Fatalf("authMethod = %q, step = %v", m.authMethod, m.step)
	}
	m.step, m.errBack = wizErr, wizEnterValue
	got, _ = m.handleErrKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = got.(wizardModel)
	if m.authMethod != "keychain" || m.enterLabel != "API key" {
		t.Errorf("authMethod = %q, label = %q; want the key field", m.authMethod, m.enterLabel)
	}
}

func wizardAtModels(askTheme bool) wizardModel {
	m := newWizardModel(true, theme.DefaultName)
	m.askTheme = askTheme
	m.provider, m.authMethod, m.keyMethod = "anthropic", "env", "env"
	m.apiModels = []provider.Model{{ID: "a"}, {ID: "b"}}
	m.step = wizPickModel
	return m
}

func press(t *testing.T, m wizardModel, keys ...tea.KeyPressMsg) wizardModel {
	t.Helper()
	for _, k := range keys {
		got, _ := m.handleKey(k)
		m = got.(wizardModel)
	}
	return m
}

// First-run setup ends on a theme step that previews as it moves and saves
// the theme shown.
func TestSetupAsksForATheme(t *testing.T) {
	down := tea.KeyPressMsg{Code: tea.KeyDown}
	enter := tea.KeyPressMsg{Code: tea.KeyEnter}
	m := press(t, wizardAtModels(true), enter)
	if m.step != wizPickTheme || m.themeName != theme.DefaultName {
		t.Fatalf("step = %v, theme = %q; want the theme step on the default", m.step, m.themeName)
	}
	m = press(t, m, down, down)
	want := theme.All()[2].Name
	if m.themeName != want {
		t.Fatalf("theme = %q after two downs, want %q", m.themeName, want)
	}
	m = press(t, m, enter)
	if m.step != wizDone || m.Result == nil || m.Result.Settings.Theme != want {
		t.Fatalf("step = %v, result = %+v", m.step, m.Result)
	}
}

// Adding a provider from the editor keeps the theme already set.
func TestAddProviderSkipsTheThemeStep(t *testing.T) {
	m := press(t, wizardAtModels(false), tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.step != wizDone || m.Result.Settings.Theme != "" {
		t.Fatalf("step = %v, theme = %q", m.step, m.Result.Settings.Theme)
	}
}

func TestCtrlCQuitsTheWizardWhileItChecks(t *testing.T) {
	m := newWizardModel(true, "default")
	m.step = wizWorking
	got, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if !got.(wizardModel).done || cmd == nil {
		t.Error("ctrl+c did nothing")
	}
}
