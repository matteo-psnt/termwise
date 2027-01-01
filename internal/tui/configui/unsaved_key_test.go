package configui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/zalando/go-keyring"

	"github.com/matteo-psnt/termwise/internal/config"
)

// acceptKey types key in the auth editor and has the provider accept it.
func acceptKey(t *testing.T, m editorModel, key string) editorModel {
	t.Helper()
	ae := fakeAuthEditor(m.cfg.Providers["fake"], "keychain", key)
	ae.step = authStepVerify
	m.authEditor = &ae
	m = send(m, ae.verifyCmd()())
	if m.authEditor != nil {
		t.Fatalf("the key was not accepted: %s", m.authEditor.inputErr)
	}
	return m
}

func TestAcceptedKeyIsStoredOnSave(t *testing.T) {
	keychain := config.ProviderConfig{Auth: "keychain", KeychainEntry: config.DefaultKeychainEntry("fake"), Model: "m"}
	tests := []struct {
		name string
		keys []tea.KeyPressMsg
		want string
	}{
		{"save", []tea.KeyPressMsg{{Code: 'q', Text: "q"}}, "new"},
		{"undo then save", []tea.KeyPressMsg{escKey, {Code: 'q', Text: "q"}}, "old"},
		{"ctrl+c", []tea.KeyPressMsg{{Code: 'c', Mod: tea.ModCtrl}}, "old"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useFakeProvider(t, "new")
			if err := config.StoreKeychain("fake", "old"); err != nil {
				t.Fatal(err)
			}
			// Pasted keys often end in a newline, which the field turns into a space.
			m := acceptKey(t, fakeEditor(t, keychain), " new ")
			for _, k := range tt.keys {
				m = send(m, k)
			}
			if m.err != nil {
				t.Fatal(m.err)
			}
			if got := storedKey(t); got != tt.want {
				t.Errorf("stored key = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRejectedKeyIsNeverStored(t *testing.T) {
	useFakeProvider(t, "old")
	if err := config.StoreKeychain("fake", "old"); err != nil {
		t.Fatal(err)
	}
	m := fakeEditor(t, config.ProviderConfig{Auth: "keychain", KeychainEntry: config.DefaultKeychainEntry("fake"), Model: "m"})
	ae := fakeAuthEditor(m.cfg.Providers["fake"], "keychain", "typo")
	ae.step = authStepVerify
	m.authEditor = &ae
	// Back to the methods, then to the rows.
	m = send(m, ae.verifyCmd()(), escKey, escKey)
	if m.authEditor != nil {
		t.Fatal("the auth editor is still open")
	}
	send(m, tea.KeyPressMsg{Code: 'q', Text: "q"})
	if got := storedKey(t); got != "old" {
		t.Errorf("stored key = %q, want the old one", got)
	}
}

// The editor's own requests must use a key it has accepted but not saved.
func TestUnsavedKeyIsUsedByTheEditor(t *testing.T) {
	last := useFakeProvider(t, "new")
	m := acceptKey(t, fakeEditor(t, config.ProviderConfig{Model: "m"}), "new")

	last.APIKey = ""
	if m = send(m, m.checkConnectivityCmd()()); !m.connOK || last.APIKey != "new" {
		t.Errorf("connOK = %v (%s), checked with %q; want the new key", m.connOK, m.connErr, last.APIKey)
	}
	last.APIKey = ""
	m = send(selectRow(t, m, rowProvModel, "fake"), enterKey)
	if m = send(m, m.modelPicker.fetchCmd()()); m.modelPicker.err != "" || last.APIKey != "new" {
		t.Errorf("picker error %q, listed with %q; want the new key", m.modelPicker.err, last.APIKey)
	}
}

func TestAddedProviderKeyIsStoredOnSave(t *testing.T) {
	useFakeProvider(t, "new")
	m := fakeEditor(t, config.ProviderConfig{})
	delete(m.cfg.Providers, "fake")
	w := fakeWizard("keychain", "new")
	w.step = wizWorking
	m.addWizard = &w
	m = send(m, w.fetchModelsCmd()(), enterKey, enterKey)
	if m.addWizard != nil || m.cfg.Providers["fake"].Model != "m" {
		t.Fatalf("the provider was not added: %+v", m.cfg.Providers)
	}
	if _, err := keyring.Get("termwise", config.DefaultKeychainEntry("fake")); err == nil {
		t.Error("the key was stored before saving")
	}
	send(m, tea.KeyPressMsg{Code: 'q', Text: "q"})
	if got := storedKey(t); got != "new" {
		t.Errorf("stored key = %q, want the new one", got)
	}
}
