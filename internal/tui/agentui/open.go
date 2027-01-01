package agentui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/fantasy"
	"charm.land/lipgloss/v2"

	agenttools "github.com/matteo-psnt/termwise/internal/agent/tools"
	"github.com/matteo-psnt/termwise/internal/config"
	"github.com/matteo-psnt/termwise/internal/envcontext"
	"github.com/matteo-psnt/termwise/internal/history"
	"github.com/matteo-psnt/termwise/internal/provider"
	"github.com/matteo-psnt/termwise/internal/systemprompt"
	"github.com/matteo-psnt/termwise/internal/theme"
	"github.com/matteo-psnt/termwise/internal/tty"
)

// sessionMode selects which agent the TUI runs. The default agent generates
// commands; explain mode breaks down a command the user already has and is
// given no command tool at all, so it cannot drift back into proposing one.
type sessionMode int

const (
	modeAgent sessionMode = iota
	modeExplain
)

// systemAndTools returns the system prompt and tool set for the mode.
func (mode sessionMode) systemAndTools(env envcontext.Context) (string, []provider.ToolDef) {
	if mode == modeExplain {
		return systemprompt.Explain(agenttools.ExplainDefs, env), agenttools.ExplainDefs
	}
	return systemprompt.Agent(agenttools.Defs, env), agenttools.Defs
}

type openProgramConfig struct {
	mode          sessionMode
	providerName  string
	model         fantasy.LanguageModel
	modelID       string
	cfgPath       string
	stdin         string
	stdinPiped    bool
	initialDraft  string
	initialPrompt string
	sessionID     string
	forceResume   bool
	shellWidget   bool
	programInput  *os.File
	programOutput *os.File
}

// Open launches the agent TUI, submitting initialPrompt unless it is empty, and
// returns the command the user accepted, if any.
func Open(
	providerName string,
	model fantasy.LanguageModel,
	modelID string,
	cfgPath string,
	initialPrompt string,
	sessionID string,
	forceResume bool,
) (string, error) {
	stdin, stdinPiped, err := readProgramStdin()
	if err != nil {
		return "", err
	}
	return openProgram(openProgramConfig{
		providerName:  providerName,
		model:         model,
		modelID:       modelID,
		cfgPath:       cfgPath,
		stdin:         stdin,
		stdinPiped:    stdinPiped,
		initialPrompt: initialPrompt,
		sessionID:     sessionID,
		forceResume:   forceResume,
	})
}

// OpenExplain launches the agent TUI in explain mode. An empty initialPrompt
// opens the input box with an explain-mode hint instead of submitting, which is
// what bare `tw explain` does.
func OpenExplain(
	providerName string,
	model fantasy.LanguageModel,
	modelID string,
	cfgPath string,
	initialPrompt string,
	sessionID string,
	forceResume bool,
) error {
	stdin, stdinPiped, err := readProgramStdin()
	if err != nil {
		return err
	}
	// `fc -ln -1 | tw explain` has already said what to explain. Asking the user
	// to type something first would make the pipe pointless; submitMessage
	// appends the stdin to this, giving the same shape as the argument form.
	if initialPrompt == "" && stdin != "" {
		initialPrompt = "Explain this command:"
	}
	_, err = openProgram(openProgramConfig{
		mode:          modeExplain,
		providerName:  providerName,
		model:         model,
		modelID:       modelID,
		cfgPath:       cfgPath,
		stdin:         stdin,
		stdinPiped:    stdinPiped,
		initialPrompt: initialPrompt,
		sessionID:     sessionID,
		forceResume:   forceResume,
	})
	return err
}

// OpenShellWidget launches the widget TUI and returns the final shell handoff command.
func OpenShellWidget(
	providerName string,
	model fantasy.LanguageModel,
	modelID string,
	cfgPath string,
	sessionID string,
	forceResume bool,
) (string, error) {
	initialDraft, _, err := readProgramStdin()
	if err != nil {
		return "", err
	}
	ttyRW, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return "", fmt.Errorf("opening /dev/tty: %w", err)
	}
	defer func() { _ = ttyRW.Close() }()

	return openProgram(openProgramConfig{
		providerName:  providerName,
		model:         model,
		modelID:       modelID,
		cfgPath:       cfgPath,
		initialDraft:  initialDraft,
		sessionID:     sessionID,
		forceResume:   forceResume,
		shellWidget:   true,
		programInput:  ttyRW,
		programOutput: ttyRW,
	})
}

func readProgramStdin() (string, bool, error) {
	stdin, piped, err := tty.ReadPiped(os.Stdin)
	if err != nil {
		return "", false, fmt.Errorf("reading stdin: %w", err)
	}
	return stdin, piped, nil
}

// sessionToResume returns the session to continue, or nil to start fresh.
// --resume falls back to the latest session from any terminal, so it works in a
// new tab; auto_resume does not, or every new tab would open an old conversation.
func sessionToResume(store *history.SessionStore, cfg openProgramConfig, autoResume bool) *history.Session {
	if store == nil || (!autoResume && !cfg.forceResume) {
		return nil
	}
	if s, ok, err := store.Load(cfg.sessionID); err == nil && ok {
		return &s
	}
	if cfg.forceResume {
		if s, ok := store.Latest(cfg.mode == modeExplain); ok {
			return &s
		}
	}
	return nil
}

func openProgram(cfg openProgramConfig) (string, error) {
	t, err := openTerminal(cfg)
	if err != nil {
		return "", err
	}
	defer t.close()
	// Both ask the terminal a question, so they come before the program
	// starts: after that the replies would be read as keys.
	cursorRow := t.cursorRow()
	hasDarkBg := lipgloss.HasDarkBackground(t.in, t.out)

	set := loadSettings(cfg)
	st := openStores(cfg.cfgPath)
	env := envcontext.Detect(context.Background(), envcontext.Options{ShellHistory: set.shellContext})
	system, toolDefs := cfg.mode.systemAndTools(env)
	m := newModel(modelConfig{
		providerName:     cfg.providerName,
		model:            cfg.model,
		modelID:          cfg.modelID,
		mode:             cfg.mode,
		system:           system,
		toolDefs:         toolDefs,
		shellWidget:      cfg.shellWidget,
		llmJudge:         set.llmJudge,
		suggestions:      set.suggestions,
		effort:           set.effort,
		themeName:        set.themeName,
		closeKey:         set.closeKey,
		hasDarkBg:        hasDarkBg,
		stdin:            cfg.stdin,
		initialDraft:     cfg.initialDraft,
		initialPrompt:    cfg.initialPrompt,
		initialSession:   sessionToResume(st.sessions, cfg, set.autoResume),
		cfgPath:          cfg.cfgPath,
		sessionID:        cfg.sessionID,
		promptHistory:    st.prompts,
		sessionStore:     st.sessions,
		exchanges:        st.exchanges,
		initialCursorRow: cursorRow,
	})
	m.warnAboutConfig()

	finalModel, err := tea.NewProgram(m, t.opts...).Run()
	if err != nil {
		return "", fmt.Errorf("TUI error: %w", err)
	}
	if model, ok := finalModel.(Model); ok {
		return model.exitShellCommand(), nil
	}
	return "", nil
}

// terminal is what the program reads keys from and draws on.
type terminal struct {
	in, out *os.File
	opts    []tea.ProgramOption
	close   func()
}

// openTerminal picks the program's input and output: those it was given, or
// stdin and stdout. A piped stdin has no keys to read, so the terminal is
// opened again for them. Mouse capture is requested per frame through
// View.MouseMode, not here.
func openTerminal(cfg openProgramConfig) (terminal, error) {
	t := terminal{in: os.Stdin, out: os.Stdout, close: func() {}}
	if cfg.programInput != nil {
		t.in = cfg.programInput
		t.opts = append(t.opts, tea.WithInput(t.in))
	}
	if cfg.programOutput != nil {
		t.out = cfg.programOutput
		t.opts = append(t.opts, tea.WithOutput(t.out))
	} else if cfg.stdinPiped {
		keys, err := os.Open("/dev/tty")
		if err != nil {
			return terminal{}, fmt.Errorf("opening /dev/tty for keyboard input: %w", err)
		}
		t.in = keys
		t.opts = append(t.opts, tea.WithInput(keys))
		t.close = func() { _ = keys.Close() }
	}
	return t, nil
}

// cursorRow is the row the cursor is on, or -1 when the terminal won't say;
// the model then anchors to the bottom.
func (t terminal) cursorRow() int {
	row, err := tty.QueryCursorRow(t.in, t.out)
	if err != nil {
		return -1
	}
	return row
}

// programSettings is what the config file decides about the TUI.
type programSettings struct {
	themeName    string
	closeKey     string
	effort       string
	llmJudge     bool
	suggestions  bool
	autoResume   bool
	shellContext bool
}

// loadSettings reads the settings, or the defaults when there is no config to
// read.
func loadSettings(cfg openProgramConfig) programSettings {
	set := programSettings{themeName: theme.DefaultName, suggestions: true}
	if cfg.cfgPath == "" {
		return set
	}
	file, _, err := config.LoadEffective(cfg.cfgPath)
	if err != nil {
		return set
	}
	return programSettings{
		themeName:    theme.Normalize(file.Settings.Theme),
		closeKey:     file.Settings.Keybinding,
		effort:       file.Providers[cfg.providerName].Effort,
		llmJudge:     config.ResolveBoolSetting(file, "llm_judge"),
		suggestions:  config.ResolveBoolSetting(file, "suggestions"),
		autoResume:   config.ResolveBoolSetting(file, "auto_resume"),
		shellContext: config.ResolveBoolSetting(file, "shell_context"),
	}
}

// stores is what is kept on disk between runs, next to the config file. Each
// is nil when there is no config path.
type stores struct {
	prompts   *history.PromptHistory
	sessions  *history.SessionStore
	exchanges *history.ExchangeLog
}

func openStores(cfgPath string) stores {
	if cfgPath == "" {
		return stores{}
	}
	dir := filepath.Dir(cfgPath)
	s := stores{
		prompts:   history.NewPromptHistory(dir),
		sessions:  history.NewSessionStore(dir),
		exchanges: history.NewExchangeLog(dir),
	}
	s.prompts.Load() //nolint:errcheck // Empty or unreadable history should not block the TUI.
	s.sessions.PruneOld()
	return s
}

// warnAboutConfig puts config warnings in the thread, where they stay on
// screen: stderr text is wiped by the alt-screen.
func (m *Model) warnAboutConfig() {
	if m.cfgPath == "" {
		return
	}
	if warnings := config.CheckConfigWarnings(m.cfgPath); len(warnings) > 0 {
		m.thread = append(m.thread, SystemEntry{
			Content: "Config warnings:\n" + strings.Join(warnings, "\n"),
		})
	}
}
