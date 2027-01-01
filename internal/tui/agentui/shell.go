package agentui

import (
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/viewport"

	"github.com/matteo-psnt/termwise/internal/agent"
	"github.com/matteo-psnt/termwise/internal/provider"
)

// shell holds state shared across every TUI mode, grouped by what it is about.
// Mode-specific state (the active mode enum, pending tool, history search
// buffer, open slash picker) stays on Model. The groups are plain values, so a
// copied Model can be changed without touching the original.
type shell struct {
	active  activeModel
	session *agent.Session
	turn    turnState
	suggest suggestionState
	hist    promptHistoryNav
	saved   savedSession
	dir     workDir

	// liveModels holds model lists fetched from login-only providers.
	liveModels map[string][]provider.Model

	// Session config
	mode        sessionMode
	system      string
	toolDefs    []provider.ToolDef
	shellWidget bool // an accepted command goes to the shell prompt, not the clipboard

	// Settings
	cfgPath       string
	llmJudge      bool
	suggestions   bool
	closeKey      string
	initialPrompt string

	// Conversation
	thread []ThreadEntry
	stdin  string
	// contextTokens is what the last request sent, as the provider counted
	// it: the conversation's real size against the context window.
	contextTokens int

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

	// Rendering
	renderer Renderer
	// renderCache keeps each thread entry's rendered text between refreshes,
	// so streaming a reply does not re-render the whole thread per chunk.
	renderCache *renderCache
	hasDarkBg   bool // detected terminal background; used to rebuild styles on theme change
	themeName   string

	// Lifecycle / exit
	quitting     bool
	shellCommand string
	lastEscAt    time.Time

	// Always-on completion dropdowns
	slashSel completionState
	atSel    completionState

	// Mouse / selection / copy toast (always-on widgets)
	links     []linkPosition
	selection selectionState
	toast     copyToast
}
