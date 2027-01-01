package configui

import (
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/config"
)

var enterKey = tea.KeyPressMsg{Code: tea.KeyEnter}

// fakeEditor opens the editor on the fake provider, with a config file in a
// temp dir.
func fakeEditor(t *testing.T, pc config.ProviderConfig) editorModel {
	t.Helper()
	cfg := config.FileConfig{SelectedProvider: "fake", Providers: map[string]config.ProviderConfig{"fake": pc}}
	return newEditorModel(filepath.Join(t.TempDir(), "config.toml"), cfg, true)
}

func send(m editorModel, msgs ...tea.Msg) editorModel {
	for _, msg := range msgs {
		got, _ := m.Update(msg)
		m = got.(editorModel)
	}
	return m
}

// selectRow moves the cursor to provider's row of the given kind.
func selectRow(t *testing.T, m editorModel, kind editorRowKind, provider string) editorModel {
	t.Helper()
	for i, r := range m.rows {
		if r.kind == kind && r.provider == provider {
			m.cursor = i
			return m
		}
	}
	t.Fatalf("no row of kind %v for %q", kind, provider)
	return m
}

func TestEditorHandlesItsOwnMessagesUnderASubScreen(t *testing.T) {
	useFakeProvider(t, "k")
	m := send(selectRow(t, fakeEditor(t, config.ProviderConfig{Model: "m"}), rowProvModel, "fake"), enterKey)
	if m.modelPicker == nil {
		t.Fatal("the model picker did not open")
	}
	if _, cmd := m.Update(m.spin.Tick()); cmd == nil {
		t.Error("the editor's spinner stopped")
	}
	if _, cmd := m.Update(m.modelPicker.spin.Tick()); cmd == nil {
		t.Error("the picker's spinner stopped")
	}
	m = send(m, m.checkConnectivityCmd()(), tea.WindowSizeMsg{Width: 50, Height: 20})
	if !m.connChecked || m.width != 50 {
		t.Errorf("connChecked = %v, width = %d; want the result and the new size", m.connChecked, m.width)
	}
}
