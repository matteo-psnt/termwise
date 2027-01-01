package agentui

import (
	"context"
	"fmt"
	"maps"
	"math"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"

	"charm.land/fantasy"

	"github.com/matteo-psnt/termwise/internal/agent"
	"github.com/matteo-psnt/termwise/internal/history"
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
		contextWindow:    contextWindowFor(cfg.providerName, cfg.modelID),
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
