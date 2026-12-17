package configui

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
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
