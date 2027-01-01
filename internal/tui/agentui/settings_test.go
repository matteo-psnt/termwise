package agentui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/config"
)

// newSettingsModel is an idle model on Haiku 5.5 with a config file on disk.
func newSettingsModel(t *testing.T) Model {
	t.Helper()
	m := newEventTestModel(t)
	m.cfgPath = writeResumeConfig(t)
	// /model opens on the recently used ones.
	if err := config.AddRecentModel(config.RecentModelsPath(m.cfgPath), "openai/gpt-5.5"); err != nil {
		t.Fatal(err)
	}
	m.providerName, m.modelID = "anthropic", "claude-haiku-5-5"
	m.state, m.ready = stateIdle, true
	m.width, m.height = 80, 30
	return m
}

func send(t *testing.T, m Model, msgs ...tea.Msg) Model {
	t.Helper()
	for _, msg := range msgs {
		next, _ := m.Update(msg)
		m = next.(Model)
	}
	return m
}

func slash(t *testing.T, m Model, line string) Model {
	t.Helper()
	next, _ := m.dispatchSlashCommand(line)
	return next.(Model)
}

var (
	keyDown  = tea.KeyPressMsg{Code: tea.KeyDown}
	keyRight = tea.KeyPressMsg{Code: tea.KeyRight}
	keyEnter = tea.KeyPressMsg{Code: tea.KeyEnter}
	keyEsc   = tea.KeyPressMsg{Code: tea.KeyEscape}
)

func lastError(m Model) string {
	if len(m.thread) > 0 {
		if e, ok := m.thread[len(m.thread)-1].(ErrorEntry); ok {
			return e.Content
		}
	}
	return ""
}

func TestFailedModelSwitchKeepsShowingTheModelInUse(t *testing.T) {
	m := newSettingsModel(t)
	m = slash(t, m, "/model")
	m = send(t, m, keyDown)
	if m.modelID == "claude-haiku-5-5" {
		t.Fatal("moving the cursor should preview another model")
	}
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "")
	m = send(t, m, keyEnter)
	if lastError(m) == "" {
		t.Fatal("switching without a key should fail")
	}
	if m.providerName != "anthropic" || m.modelID != "claude-haiku-5-5" {
		t.Errorf("shows %s/%s, but requests still go to claude-haiku-5-5", m.providerName, m.modelID)
	}
}

func TestCancelledModelPickerRestoresAModelTheCatalogDoesNotKnow(t *testing.T) {
	m := newSettingsModel(t)
	m.modelID = "my-own-model"
	// The cursor starts on the first row: step off it and back.
	m = send(t, slash(t, m, "/model"), keyDown, tea.KeyPressMsg{Code: tea.KeyUp})
	if m.modelID == "my-own-model" {
		t.Fatal("moving the cursor should preview another model")
	}
	m = send(t, m, keyEsc)
	if m.modelID != "my-own-model" {
		t.Errorf("model after Esc = %s", m.modelID)
	}
}

func TestEffortOffersEveryLevelTheModelTakes(t *testing.T) {
	m := newSettingsModel(t)
	m.effort = "xhigh"
	if got := send(t, slash(t, m, "/effort"), keyRight, keyEsc); got.effort != "xhigh" {
		t.Errorf("effort after Esc = %q, want xhigh kept", got.effort)
	}
	m = slash(t, m, "/effort max")
	if m.effort != "max" {
		t.Errorf("effort = %q (%s), want max", m.effort, lastError(m))
	}
	if m = slash(t, m, "/effort lots"); !strings.Contains(lastError(m), "max") {
		t.Errorf("error should list the valid levels: %q", lastError(m))
	}
}

func TestSettingThatCannotBeSavedSaysSo(t *testing.T) {
	for _, line := range []string{"/theme nord", "/effort low", "/model openai/gpt-5.5"} {
		t.Run(line, func(t *testing.T) {
			m := newSettingsModel(t)
			dir := filepath.Dir(m.cfgPath)
			if err := os.Chmod(dir, 0o500); err != nil { //nolint:gosec // A read-only directory is the point.
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(dir, 0o700) }) //nolint:gosec // Lets TempDir clean up.
			if os.Geteuid() == 0 {
				t.Skip("root can write anywhere")
			}
			if got := lastError(slash(t, m, line)); !strings.Contains(got, "this session only") {
				t.Errorf("thread ends with %q", got)
			}
		})
	}
}

// With a key in the environment and no config file, the first saved setting
// must not hide the provider that key gives.
func TestFirstSavedSettingKeepsTheEnvironmentsProvider(t *testing.T) {
	m := newSettingsModel(t)
	if err := os.Remove(m.cfgPath); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OPENAI_API_KEY", "")
	slash(t, m, "/theme nord")
	cfg, rc, err := config.LoadAndResolve(m.cfgPath)
	if err != nil || cfg.Settings.Theme != "nord" || rc.ProviderName != "anthropic" {
		t.Errorf("theme %q, provider %q, err %v", cfg.Settings.Theme, rc.ProviderName, err)
	}
}

func TestKeyCaptureTakesTheCurrentKeyAndQuestionMark(t *testing.T) {
	for _, key := range []tea.KeyPressMsg{{Code: 't', Mod: tea.ModCtrl}, {Code: '?', Text: "?"}} {
		m := newSettingsModel(t)
		m.closeKey = "^T"
		m = m.openConfigEditor()
		def, _ := config.FindSetting("keybinding")
		m = openConfigValuePicker(m, def)
		m = send(t, m, key)
		if m.quitting || m.showHelp {
			t.Errorf("%s while capturing: quitting=%v help=%v", key, m.quitting, m.showHelp)
		}
	}
}

func TestFrameHeightMatchesWhatIsDrawn(t *testing.T) {
	for name, change := range map[string]func(Model) Model{
		"help":              func(m Model) Model { m.showHelp = true; return m },
		"search with lines": func(m Model) Model { m.state = stateHistSearch; m.input.SetValue("a\nb\nc"); return m },
	} {
		t.Run(name, func(t *testing.T) {
			m := send(t, change(newSettingsModel(t)), nil)
			if drawn := strings.Count(m.renderedView(), "\n") + 1; drawn != m.totalViewHeight() {
				t.Errorf("drew %d rows, counted %d", drawn, m.totalViewHeight())
			}
		})
	}
}

func TestFormatTokensGroupsEveryThreeDigits(t *testing.T) {
	for n, want := range map[int]string{999: "999", 1000: "1,000", 1000000: "1,000,000", 12345678: "12,345,678"} {
		if got := formatTokens(n); got != want {
			t.Errorf("formatTokens(%d) = %s, want %s", n, got, want)
		}
	}
}

func TestKeyTheShellNeedsIsRefused(t *testing.T) {
	m := newSettingsModel(t)
	m = m.openConfigEditor()
	def, _ := config.FindSetting("keybinding")
	m = openConfigValuePicker(m, def)
	m = send(t, m, tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl})
	if !m.capturingKey() || m.configEditor.refused != "Ctrl+D closes the shell" {
		t.Fatalf("Ctrl+D should be refused: capturing=%v reason=%q", m.capturingKey(), m.configEditor.refused)
	}
	m = send(t, m, tea.KeyPressMsg{Code: 'g', Mod: tea.ModCtrl})
	cfg, _, err := config.LoadConfig(m.cfgPath)
	if err != nil || def.Resolve(cfg) != "^G" {
		t.Errorf("saved %q, err %v, want ^G", def.Resolve(cfg), err)
	}
}
