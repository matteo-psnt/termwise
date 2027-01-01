package agentui

import (
	"context"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/matteo-psnt/termwise/internal/cliname"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"

	"charm.land/fantasy"

	"github.com/matteo-psnt/termwise/internal/agent"
	"github.com/matteo-psnt/termwise/internal/catalog"
	"github.com/matteo-psnt/termwise/internal/config"
	"github.com/matteo-psnt/termwise/internal/history"
	"github.com/matteo-psnt/termwise/internal/keybinding"
	"github.com/matteo-psnt/termwise/internal/provider"
	"github.com/matteo-psnt/termwise/internal/theme"
)

type tuiState int

const (
	stateIdle                tuiState = iota
	stateThinking                     // waiting for model
	stateApproval                     // waiting for bash approval
	stateJudging                      // LLM judging a bash command
	stateAskPicker                    // waiting for ask answer
	stateHistSearch                   // Ctrl+R reverse search through prompt history
	stateCommandProposal              // model proposed a shell command; awaiting accept/dismiss/edit
	stateCommandProposalEdit          // user is editing the proposed shell command before accepting
	stateSlashPicker                  // slash-command sub-picker (e.g. /effort, /model)
	stateConfigEditor                 // /config two-level settings editor
)

// histSearchState holds the state for Ctrl+R reverse search.
type histSearchState struct {
	query   string
	matches []string
	idx     int
}

// Model is the bubbletea model for the agent TUI. Shared, always-relevant
// state lives on the embedded shell; mode-local state (the active mode enum,
// pending tool, history-search buffer, open slash picker) lives here.
type Model struct {
	shell

	state        tuiState
	pending      pendingToolState
	typeahead    typeahead
	proposal     proposalState
	histSearch   histSearchState
	slashPicker  *slashPicker
	configEditor *configEditor
}

type escTimeoutMsg struct{}

type initialPromptMsg struct {
	prompt string
}

// modelConfig is everything newModel needs to build a Model. It exists because
// the constructor had grown to nineteen positional parameters — long enough
// that three later additions were being assigned after construction instead,
// which split "what a Model starts as" across two places.
type modelConfig struct {
	// Session
	providerName string
	model        fantasy.LanguageModel
	modelID      string
	mode         sessionMode
	system       string
	toolDefs     []provider.ToolDef
	shellWidget  bool

	// Settings
	llmJudge    bool
	suggestions bool
	effort      string
	themeName   string
	closeKey    string
	hasDarkBg   bool

	// Starting content
	stdin          string
	initialDraft   string
	initialPrompt  string
	initialSession *history.Session

	// Persistence
	cfgPath       string
	sessionID     string
	promptHistory *history.PromptHistory
	sessionStore  *history.SessionStore
	exchanges     *history.ExchangeLog

	// Layout. -1 means the cursor row is unknown; clampAnchor pins to the
	// bottom on the first WindowSizeMsg.
	initialCursorRow int
}

// newModel constructs the TUI model.
func newModel(cfg modelConfig) Model {
	ta := textarea.New()
	ta.Prompt = ""
	ta.ShowLineNumbers = false
	ta.Placeholder = ""
	// Grow with the content (Shift/Alt+Enter and \-Enter insert newlines) up to
	// a cap, then scroll internally.
	ta.DynamicHeight = true
	ta.MinHeight = 1
	ta.MaxHeight = maxInputRows
	ta.SetValue(cfg.initialDraft)
	ta.Focus()

	sp := spinner.New()
	sp.Spinner = spinner.MiniDot

	contextWindow := 32_000
	if md, ok := catalog.Lookup(cfg.providerName, cfg.modelID); ok && md.ContextWindow > 0 {
		contextWindow = md.ContextWindow
	}

	ctx, cancel := newGenerationContext()
	suggestionCtx, suggestionCancel := context.WithCancel(context.Background())

	sh := shell{
		model:            cfg.model,
		providerName:     cfg.providerName,
		modelID:          cfg.modelID,
		mode:             cfg.mode,
		system:           cfg.system,
		toolDefs:         cfg.toolDefs,
		shellWidget:      cfg.shellWidget,
		contextWindow:    contextWindow,
		llmJudge:         cfg.llmJudge,
		suggestions:      cfg.suggestions,
		effort:           cfg.effort,
		initialPrompt:    cfg.initialPrompt,
		stdin:            cfg.stdin,
		input:            ta,
		spin:             sp,
		ctx:              ctx,
		cancel:           cancel,
		suggestionCtx:    suggestionCtx,
		suggestionCancel: suggestionCancel,
		renderer:         newRenderer(cfg.hasDarkBg, theme.Get(cfg.themeName), 0),
		renderCache:      &renderCache{},
		streamIdx:        -1,
		hasDarkBg:        cfg.hasDarkBg,
		themeName:        cfg.themeName,
		closeKey:         cfg.closeKey,
		promptHistory:    cfg.promptHistory,
		histIdx:          -1,
		sessionStore:     cfg.sessionStore,
		sessionID:        cfg.sessionID,
		exchanges:        cfg.exchanges,
		cfgPath:          cfg.cfgPath,
		workDir:          workDirShort(),
		cwd:              workDirFull(),
		tuiTopRow:        cfg.initialCursorRow,
	}
	// Cursor query failed; clampAnchor will pin to the bottom on first WindowSizeMsg.
	if cfg.initialCursorRow < 0 {
		sh.tuiTopRow = math.MaxInt32
	}
	if sh.cwd != "" {
		sh.gitBranch = gitBranch(sh.cwd)
	}
	sh.input.SetStyles(inputStyles(cfg.hasDarkBg, sh.renderer.styles.Suggestion))

	sh.session = agent.NewSession(agent.SessionConfig{})
	if cfg.initialSession != nil && len(cfg.initialSession.Messages) > 0 {
		sh.session.SetHistory(cfg.initialSession.Messages)
		sh.thread = deserializeThread(cfg.initialSession.Thread)
	} else if cfg.stdin != "" {
		sh.thread = append(sh.thread, UserEntry{
			Content: fmt.Sprintf("[stdin: %d lines]", strings.Count(cfg.stdin, "\n")+1),
		})
	}

	m := Model{shell: sh}
	if cfg.initialSession != nil && len(cfg.initialSession.Messages) > 0 {
		m.resumeModel(cfg.initialSession)
	}
	return m
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.spin.Tick, fetchLiveModels(m.cfgPath)}
	if prompt := strings.TrimSpace(m.initialPrompt); prompt != "" {
		cmds = append(cmds, func() tea.Msg { return initialPromptMsg{prompt: prompt} })
	}
	return tea.Batch(cmds...)
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	newModel, cmd := m.updateInner(msg)
	if mm, ok := newModel.(Model); ok {
		newModel = mm.fitViewport().clampAnchor()
	}
	return newModel, cmd
}

func (m Model) updateInner(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		return m.handleWindowSize(msg)
	case resizeSettledMsg:
		return m.handleResizeSettled(msg)
	case repaintMsg:
		m.resize.flip = !m.resize.flip
		return m, nil
	case spinner.TickMsg:
		return m.handleSpinnerTick(msg)
	case generationMsg:
		return m.handleGenerationMsg(msg)
	case liveModelsMsg:
		live := make(map[string][]provider.Model, len(m.liveModels)+1)
		maps.Copy(live, m.liveModels)
		live[msg.provider] = msg.models
		m.liveModels = live
		return m, nil

	case suggestionMsg:
		return m.handleSuggestionMsg(msg)
	case initialPromptMsg:
		return m.handleInitialPrompt(msg.prompt)
	case escTimeoutMsg:
		m.lastEscAt = time.Time{}
		return m, nil
	case copyToastTimeoutMsg:
		m.copyToastUntil = time.Time{}
		m.copyToastMsg = ""
		return m, nil
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	case tea.PasteMsg:
		return m.handlePaste(msg)
	case tea.MouseMsg:
		if handled, newM, cmd := m.handleMouseMsg(msg); handled {
			return newM, cmd
		}
	}

	return m.updateViewportOnly(msg)
}

// clampAnchor enforces tuiTopRow + totalViewHeight() <= m.height. When state
// inflates the rendered height past what fits below the current anchor, the
// terminal scrolls and tuiTopRow moves up to track that.
func (m Model) clampAnchor() Model {
	if m.height <= 0 {
		return m
	}
	totalH := m.totalViewHeight()
	maxTop := max(m.height-totalH, 0)
	if m.tuiTopRow > maxTop {
		m.tuiTopRow = maxTop
	}
	m.tuiTopRow = max(m.tuiTopRow, 0)
	return m
}

func (m Model) quit() (tea.Model, tea.Cmd) {
	m.suggestionCancel()
	m.cancel()
	m.waitForRun()
	m.saveSession()
	m.quitting = true
	return m, tea.Quit
}

// quitWait bounds how long quitting waits for a cancelled run to unwind.
const quitWait = time.Second

// waitForRun drains a cancelled run's events until its channel closes, so the
// history it leaves (the interrupted note included) is what gets saved.
func (m *Model) waitForRun() {
	if m.events == nil {
		return
	}
	deadline := time.After(quitWait)
	for {
		select {
		case _, ok := <-m.events:
			if !ok {
				return
			}
		case <-deadline:
			return
		}
	}
}

// saveSession persists the current conversation to disk if a session ID is set.
func (m *Model) saveSession() {
	if m.sessionStore == nil || m.sessionID == "" {
		return
	}
	msgs := m.session.History()
	if len(msgs) == 0 {
		return
	}
	s := history.Session{
		ID:           m.sessionID,
		ProviderName: m.providerName,
		ModelID:      m.modelID,
		Messages:     msgs,
		Thread:       serializeThread(m.thread),
	}
	m.sessionStore.Save(s) //nolint:errcheck // Session persistence is best-effort during UI updates.
}

func (m *Model) setShellCommand(content string) {
	m.shellCommand = strings.TrimSpace(content)
}

func (m *Model) clearShellCommand() {
	m.shellCommand = ""
}

func (m Model) exitShellCommand() string {
	return m.shellCommand
}

// handleKey handles all keyboard input based on current state.
func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// The quit keys leave without accepting: a pending proposal must not
	// replace the line the user had typed. Only the accept key hands it on.
	if msg.String() == "ctrl+c" {
		m.clearShellCommand()
		return m.quit()
	}
	if m.closeKey != "" && !m.capturingKey() {
		if zsh, ok := keybinding.KeyMsgToZsh(msg.Key()); ok && zsh == m.closeKey {
			m.clearShellCommand()
			return m.quit()
		}
	}

	// When the help overlay is visible, any non-quit key closes it without further action.
	// This prevents keystrokes from silently reaching hidden inputs (e.g. the textinput).
	if m.showHelp {
		m.showHelp = false
		return m, nil
	}

	if cmd, held := m.holdKey(msg); held {
		return m, cmd
	}

	if msg.String() == "?" && !m.typing() {
		m.showHelp = true
		return m, nil
	}

	if md := modeFor(m.state); md != nil {
		return md.handleKey(m, msg)
	}
	return m, nil
}

// typing reports whether a printable key is text rather than a command. The
// prompt counts once something is in it: ? at an empty one asks for help.
func (m Model) typing() bool {
	switch m.state {
	case stateIdle, stateThinking, stateJudging:
		return m.input.Value() != ""
	case stateCommandProposalEdit, stateHistSearch:
		return true
	case stateCommandProposal:
		return m.proposal.telling
	case stateAskPicker:
		return m.pending.picker != nil && m.pending.picker.onOther()
	case stateSlashPicker:
		return m.slashPicker != nil && m.slashPicker.filterable
	case stateConfigEditor:
		return m.capturingKey()
	}
	return false
}

// handlePaste puts pasted text in the field on screen. With none there it is
// dropped: the prompt is hidden, and the text would turn up in it later.
func (m Model) handlePaste(msg tea.PasteMsg) (tea.Model, tea.Cmd) {
	if m.showHelp {
		m.showHelp = false
		return m, nil
	}
	// The fields other than the prompt are one line.
	line := strings.Join(strings.FieldsFunc(msg.Content, unicode.IsControl), " ")
	switch m.state {
	case stateIdle, stateThinking, stateJudging, stateCommandProposalEdit:
		m.cancelHistoryNav()
		return m.updateInputAndResetCompletions(msg)
	case stateHistSearch:
		m.setHistQuery(m.histSearch.query + line)
	case stateCommandProposal:
		if m.proposal.telling {
			m.proposal.reason += line
		}
	case stateAskPicker:
		if p := m.pending.picker; p != nil {
			p.typeAnswer(line)
		}
	case stateSlashPicker:
		if p := m.slashPicker; p != nil && p.filterable {
			before := p.focused()
			p.typeFilter(line)
			return m.previewFocused(before), nil
		}
	}
	return m, nil
}

// modes maps each TUI state to the mode that owns key handling for it.
// Lookups return nil for unknown states (defensive — every defined state
// has an entry).
var modes = map[tuiState]mode{
	stateIdle:                idleMode{},
	stateThinking:            thinkingMode{},
	stateJudging:             thinkingMode{},
	stateApproval:            approvalMode{},
	stateCommandProposal:     commandProposalMode{},
	stateCommandProposalEdit: commandProposalEditMode{},
	stateAskPicker:           askPickerMode{},
	stateSlashPicker:         slashPickerMode{},
	stateConfigEditor:        configEditorMode{},
	stateHistSearch:          histSearchMode{},
}

func modeFor(s tuiState) mode { return modes[s] }

// resumeModel switches to the provider and model a resumed session used, in
// memory only: the default for new sessions stays as configured. When that
// model cannot be set up any more, the current one stays and the thread
// says so.
func (m *Model) resumeModel(s *history.Session) {
	if s == nil || s.ProviderName == "" || s.ModelID == "" {
		return
	}
	if s.ProviderName == m.providerName && s.ModelID == m.modelID {
		return
	}
	if err := m.applyModel(s.ProviderName, s.ModelID); err != nil {
		m.thread = append(m.thread, SystemEntry{Content: fmt.Sprintf(
			"This conversation used %s, which isn't set up now; continuing on %s.", s.ModelID, m.modelID)})
	}
}

// applyModel swaps the active provider client to the given provider+model
// in memory only. Existing conversation messages are preserved. Use this for
// live preview while a picker is open; pair with persistActiveModel to write
// the selection to disk on commit.
func (m *Model) applyModel(providerName, modelID string) error {
	if m.cfgPath == "" {
		return fmt.Errorf("no config path available to resolve auth for %q", providerName)
	}
	cfg, _, err := config.LoadEffective(m.cfgPath)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}
	pc, ok := cfg.Providers[providerName]
	if !ok {
		return fmt.Errorf("provider %q has no config block — run `%s config` to add it", providerName, cliname.Name())
	}
	auth, err := config.ResolveAuth(providerName, pc)
	if err != nil {
		return fmt.Errorf("resolving auth for %q: %w", providerName, err)
	}
	model, err := config.NewModelFromResolved(config.ResolvedConfig{
		ProviderName: providerName,
		Model:        modelID,
		APIKey:       auth.APIKey,
		BaseURL:      auth.BaseURL,
	})
	if err != nil {
		return fmt.Errorf("building model: %w", err)
	}

	m.model = model
	m.providerName = providerName
	m.modelID = modelID
	m.effort = pc.Effort
	m.contextWindow = contextWindowFor(providerName, modelID)
	return nil
}

// contextWindowFor returns a model's context window, or a cautious guess for
// one the catalog does not know.
func contextWindowFor(providerName, modelID string) int {
	if md, ok := catalog.Lookup(providerName, modelID); ok && md.ContextWindow > 0 {
		return md.ContextWindow
	}
	return 32_000
}

// persistActiveModel writes the currently active provider+model to the config
// file as the selected provider and that provider's default model.
func (m *Model) persistActiveModel() {
	m.saveConfig(func(cfg *config.FileConfig) {
		pc := cfg.Providers[m.providerName]
		pc.Model = m.modelID
		cfg.Providers[m.providerName] = pc
		cfg.SelectedProvider = m.providerName
	})
}

// applyTheme rebuilds the renderer with the given theme name.
func (m *Model) applyTheme(name string) {
	m.themeName = name
	m.renderer = newRenderer(m.hasDarkBg, theme.Get(name), m.renderWidth())
	m.input.SetStyles(inputStyles(m.hasDarkBg, m.renderer.styles.Suggestion))
}

// openSlashPicker activates the slash-picker sub-TUI for the given command.
func (m Model) handleInitialPrompt(prompt string) (tea.Model, tea.Cmd) {
	if m.state != stateIdle {
		return m, nil
	}
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return m, nil
	}
	m.initialPrompt = ""
	if m.promptHistory != nil {
		m.promptHistory.Push(prompt) //nolint:errcheck // Prompt history should not block sending a message.
	}
	return m.submitMessage(prompt)
}

func (m Model) submitCurrentInput() (tea.Model, tea.Cmd) {
	// Backslash-Enter is the portable newline fallback: a trailing "\" turns
	// Enter into a line break instead of a submit, for terminals that can't
	// report a real Shift+Enter.
	if v := m.input.Value(); strings.HasSuffix(v, "\\") {
		m.input.SetValue(v[:len(v)-1] + "\n")
		m.input.MoveToEnd()
		return m, nil
	}
	text := strings.TrimSpace(m.input.Value())
	if text == "" {
		return m, nil
	}
	m.input.SetValue("")
	m.histIdx = -1
	m.histDraft = ""
	if m.promptHistory != nil {
		m.promptHistory.Push(text) //nolint:errcheck // Prompt history should not block sending a message.
	}
	if strings.HasPrefix(text, "/") {
		return m.dispatchSlashCommand(text)
	}
	return m.submitMessage(text)
}

func (m Model) dismissCommandProposal() (tea.Model, tea.Cmd) {
	m.clearShellCommand()
	m.state = stateIdle
	m.refreshViewport()
	return m, m.startSuggestion()
}

// editCommandProposal loads the proposed command into the input for editing.
func (m Model) editCommandProposal() (tea.Model, tea.Cmd) {
	m.proposal.draft = m.input.Value()
	m.input.SetValue(m.shellCommand)
	m.input.CursorEnd()
	m.state = stateCommandProposalEdit
	return m, nil
}

// workDirFull returns the absolute working directory, or "." when it cannot be
// determined — ReadDir(".") then still lists something sensible.
func workDirFull() string {
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return wd
}

// workDirShort is the working directory with the home directory as ~.
func workDirShort() string {
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if wd == home {
			return "~"
		}
		if rest, ok := strings.CutPrefix(wd, home+string(filepath.Separator)); ok {
			return "~" + string(filepath.Separator) + rest
		}
	}
	return wd
}

// gitBranch names the branch checked out in dir or the nearest folder above
// it with a .git, or the short commit when detached. It reads .git/HEAD
// rather than running git, to keep startup quick, and is empty outside a
// repository.
func gitBranch(dir string) string {
	for {
		dotGit := filepath.Join(dir, ".git")
		if fi, err := os.Stat(dotGit); err == nil {
			gitDir := dotGit
			if !fi.IsDir() {
				// A worktree or submodule: .git names the real git dir.
				data, err := os.ReadFile(dotGit)
				if err != nil {
					return ""
				}
				p, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir: ")
				if !ok {
					return ""
				}
				if !filepath.IsAbs(p) {
					p = filepath.Join(dir, p)
				}
				gitDir = p
			}
			head, err := os.ReadFile(filepath.Join(gitDir, "HEAD"))
			if err != nil {
				return ""
			}
			h := strings.TrimSpace(string(head))
			if ref, ok := strings.CutPrefix(h, "ref: refs/heads/"); ok {
				return ref
			}
			return h[:min(len(h), 7)]
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func (m Model) modelShortName() string {
	md, ok := catalog.Lookup(m.providerName, m.modelID)
	if !ok {
		return m.modelID
	}
	return strings.TrimPrefix(md.Name, "Claude ")
}
