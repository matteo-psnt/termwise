package agentui

import (
	"context"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/viewport"

	"charm.land/fantasy"

	"github.com/matteo-psnt/termwise/internal/agent"
	"github.com/matteo-psnt/termwise/internal/history"
	"github.com/matteo-psnt/termwise/internal/provider"
)

// shell holds state shared across every TUI mode. Mode-specific state (the
// active mode enum, pending tool, history search buffer, open slash picker)
// stays on Model.
type shell struct {
	// liveModels holds model lists fetched from login-only providers.
	liveModels map[string][]provider.Model

	// Session config
	model         fantasy.LanguageModel
	session       *agent.Session
	providerName  string
	modelID       string
	mode          sessionMode
	system        string
	toolDefs      []provider.ToolDef
	contextWindow int

	// Settings
	llmJudge      bool
	suggestions   bool
	effort        string
	initialPrompt string

	// Conversation
	thread []ThreadEntry
	stdin  string
	// contextTokens is what the last request sent, as the provider counted
	// it: the conversation's real size against the context window.
	contextTokens int
	// turnPrompt is the prompt that started the current turn, for the
	// exchange log.
	turnPrompt string

	// Always-on components
	vp    viewport.Model
	input textarea.Model
	spin  spinner.Model

	// Layout
	width        int
	height       int
	ready        bool
	userScrolled bool
	showHelp     bool
	tuiTopRow    int
	// resize follows a burst of resizes until the rows the terminal left
	// behind are cleared.
	resize resizeState

	// In-flight generation
	events <-chan agent.Event // the running turn's events; nil when idle
	// streamIdx and thinkIdx point at the thread entries the current text
	// and thinking deltas are appended to; -1 when none is open.
	streamIdx int
	thinkIdx  int
	// thinkStart is when the reasoning at thinkIdx began, for "Thought for".
	thinkStart time.Time
	// queued holds prompts typed while a turn was running. They are sent,
	// joined, as one prompt when the turn ends.
	queued           []string
	turnStartedAt    time.Time // when the current turn began, for the elapsed counter
	activity         string    // what the agent is doing right now, shown while thinking
	ctx              context.Context
	cancel           context.CancelFunc
	nextGeneration   uint64
	activeGeneration uint64

	// Sidecar suggestion engine
	suggestion       string
	suggestionCtx    context.Context
	suggestionCancel context.CancelFunc
	nextSuggestion   uint64
	activeSuggestion uint64

	// Rendering
	renderer Renderer
	// renderCache keeps each thread entry's rendered text between refreshes,
	// so streaming a reply does not re-render the whole thread per chunk.
	renderCache *renderCache
	hasDarkBg   bool // detected terminal background; used to rebuild styles on theme change
	themeName   string

	// Lifecycle / exit
	closeKey     string
	quitting     bool
	shellCommand string
	lastEscAt    time.Time

	// History navigation (always available from idle)
	promptHistory *history.PromptHistory
	histIdx       int
	histDraft     string

	// Session persistence
	sessionStore *history.SessionStore
	sessionID    string

	// Append-only record of completed turns, for judging output quality later.
	exchanges *history.ExchangeLog

	// Paths
	cfgPath string
	workDir string // the working directory, home as ~
	// gitBranch is the branch checked out there, for the start screen.
	gitBranch string
	// cwd is the full working directory, resolved once at construction. The
	// @-dropdown lists relative to it on every keystroke, so it must not be an
	// os.Getwd() call per key.
	cwd string

	// Always-on completion dropdowns
	slashSel completionState
	atSel    completionState

	// Mouse / selection / copy toast (always-on widgets)
	links          []linkPosition
	selection      selectionState
	copyToastUntil time.Time
	copyToastMsg   string
}
