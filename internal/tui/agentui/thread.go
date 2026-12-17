package agentui

import (
	"fmt"
	"strings"

	"charm.land/glamour/v2"
	"charm.land/glamour/v2/styles"
	"charm.land/lipgloss/v2"

	"github.com/matteo-psnt/termwise/internal/theme"
	"github.com/matteo-psnt/termwise/internal/tui/look"
)

// Renderer holds the config needed to render thread entries.
// Passed as a value to each entry's render method, keeping rendering stateless
// with all presentation config in one place.
type Renderer struct {
	styles  Styles
	look    look.Styles
	glamour *glamour.TermRenderer
	// width is the wrap width for text glamour does not render (thinking).
	// Zero means do not wrap.
	width int
}

func newRenderer(hasDarkBg bool, palette theme.Palette, width int) Renderer {
	cfg := styles.LightStyleConfig
	if hasDarkBg {
		cfg = styles.DarkStyleConfig
	}
	var zero uint
	cfg.Document.Margin = &zero

	// glamour's default style configs prefix H2-H6 with their literal markdown
	// ("## ", "### "), which renders as visible punctuation in the thread. The
	// system prompt used to work around this by telling the model to avoid
	// anything below H1; clearing the prefixes fixes it at the source. Weight
	// and colour still separate the levels.
	cfg.H2.Prefix = ""
	cfg.H3.Prefix = ""
	cfg.H4.Prefix = ""
	cfg.H5.Prefix = ""
	cfg.H6.Prefix = ""

	// Wrap to the viewport. WithWordWrap(0) disables wrapping entirely, which
	// left every paragraph longer than the pane clipped mid-word at the right
	// edge — the text was not just unwrapped, it was gone. Width is 0 before the
	// first WindowSizeMsg; glamour treats that as "no wrapping", which is the
	// right behaviour until the real width arrives and the renderer is rebuilt.
	gr, _ := glamour.NewTermRenderer(glamour.WithStyles(cfg), glamour.WithWordWrap(width))
	return Renderer{
		styles:  newStyles(hasDarkBg, palette),
		look:    look.New(hasDarkBg, palette),
		glamour: gr,
		width:   width,
	}
}

// RenderThread renders all thread entries joined by newlines. With a cache,
// an entry that has not changed since the last call with the same renderer
// is not rendered again: markdown rendering is the slow part of a refresh,
// and a streamed reply refreshes many times a second.
func (r Renderer) RenderThread(entries []ThreadEntry, cache *renderCache) string {
	if len(entries) == 0 {
		return ""
	}
	if cache != nil && cache.glamour != r.glamour {
		*cache = renderCache{glamour: r.glamour}
	}
	var b strings.Builder
	for i, e := range entries {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(cache.render(r, i, e))
	}
	if cache != nil && len(cache.entries) > len(entries) {
		cache.entries = cache.entries[:len(entries)]
	}
	return b.String()
}

// renderCache holds the last rendered text of each thread entry by position.
// It belongs to one renderer: a new renderer (resize, theme) clears it.
type renderCache struct {
	glamour *glamour.TermRenderer
	entries []cachedEntry
}

type cachedEntry struct {
	entry ThreadEntry
	out   string
}

func (c *renderCache) render(r Renderer, i int, e ThreadEntry) string {
	if c == nil {
		return e.render(r)
	}
	if i < len(c.entries) && c.entries[i].entry == e {
		return c.entries[i].out
	}
	out := e.render(r)
	if i < len(c.entries) {
		c.entries[i] = cachedEntry{entry: e, out: out}
	} else {
		c.entries = append(c.entries, cachedEntry{entry: e, out: out})
	}
	return out
}

// ThreadEntry is any displayable item in the conversation thread.
type ThreadEntry interface {
	render(r Renderer) string
}

// threadGutter is the width every thread entry is indented by — the "◆ " or
// "› " symbol and the hanging indent that lines continuation up under it. Wrap
// width has to account for it or wrapped lines overrun the pane by exactly this
// much.
const threadGutter = 2

// UserEntry is a message typed by the user.
type UserEntry struct{ Content string }

func (e UserEntry) render(r Renderer) string {
	return r.styles.UserSymbol.Render("› ") + hangingIndent(e.Content, 2)
}

// AssistantEntry is text output from the model (direct or via the respond tool).
type AssistantEntry struct{ Content string }

func (e AssistantEntry) render(r Renderer) string {
	text := strings.TrimLeft(renderMarkdown(e.Content, r.glamour), "\n")
	return r.styles.TWSymbol.Render("◆ ") + hangingIndent(text, 2)
}

// ThinkingEntry is the model's reasoning, shown dimmed and cut to its last
// few lines: it explains a turn but is not the answer.
type ThinkingEntry struct{ Content string }

func (e ThinkingEntry) render(r Renderer) string {
	text := strings.TrimSpace(e.Content)
	if text == "" {
		return r.styles.ActionHints.Render("✻ thinking…")
	}
	if r.width > 0 {
		text = lipgloss.Wrap(text, r.width, "")
	}
	lines := strings.Split(text, "\n")
	hidden := 0
	if len(lines) > maxDisplayLines {
		hidden = len(lines) - maxDisplayLines
		lines = lines[hidden:]
	}
	var b strings.Builder
	b.WriteString(r.styles.ActionHints.Render("✻ "))
	if hidden > 0 {
		b.WriteString(r.styles.ActionHints.Render(fmt.Sprintf("… %d earlier lines", hidden)) + "\n  ")
	}
	b.WriteString(r.styles.ActionHints.Render(hangingIndent(strings.Join(lines, "\n"), 2)))
	return b.String()
}

// Tool call/result visual conventions:
//
//	⏺ bash(ls -la)
//	  ⎿  total 24
//	     drwxr-xr-x 3 user staff
//	     …
//	     12 more lines
//
// The call lives at column 0 so it reads as flush with normal thread content;
// the result corner glyph sits at column 2 and continuation lines align under
// the corner's content (column 5) so the result nests visibly beneath.
const (
	toolCallPrefix       = ""
	toolResultPrefix     = "  "
	toolResultContPrefix = "     "
	maxDisplayLines      = 5
)

// ToolCallEntry shows a tool being invoked.
type ToolCallEntry struct {
	ID     string // the call's ID, so its result can be placed under it
	Name   string // e.g. "bash"
	Detail string // e.g. the command or path
}

func (e ToolCallEntry) render(r Renderer) string {
	icon := r.styles.TWSymbol.Render("⏺ ")
	name := strings.ToLower(e.Name)
	body := name
	if e.Detail != "" {
		body = name + r.styles.ToolCall.Render("("+e.Detail+")")
	}
	return toolCallPrefix + icon + body
}

// ToolResultEntry shows the output of a tool call.
type ToolResultEntry struct {
	Content string
	IsError bool
}

func (e ToolResultEntry) render(r Renderer) string {
	lines := strings.Split(strings.TrimRight(e.Content, "\n"), "\n")
	total := len(lines)
	display := lines
	truncated := 0
	if total > maxDisplayLines {
		display = lines[:maxDisplayLines]
		truncated = total - maxDisplayLines
	}
	if len(display) == 0 {
		return ""
	}

	contentStyle := r.styles.ToolOutput
	if e.IsError {
		contentStyle = r.styles.Error
	}
	marker := r.styles.ToolCall.Render("⎿  ")

	var b strings.Builder
	b.WriteString(toolResultPrefix + marker + contentStyle.Render(display[0]))
	for _, l := range display[1:] {
		b.WriteString("\n" + toolResultContPrefix + contentStyle.Render(l))
	}
	if truncated > 0 {
		b.WriteString("\n" + toolResultContPrefix +
			r.styles.ToolCall.Render(fmt.Sprintf("… %d more lines", truncated)))
	}
	return b.String()
}

// CommandEntry shows a shell command the model wants to push to the shell buffer.
type CommandEntry struct{ Content string }

func (e CommandEntry) render(r Renderer) string {
	return r.styles.TWSymbol.Render("◆ ") + "$ " + r.styles.Command.Render(hangingIndent(e.Content, 4))
}

// ErrorEntry shows an inline error message.
type ErrorEntry struct{ Content string }

func (e ErrorEntry) render(r Renderer) string {
	return r.styles.Error.Render("Error: " + hangingIndent(e.Content, 2))
}

// SystemEntry is an informational message from termwise itself
// (e.g. /help output).
type SystemEntry struct{ Content string }

func (e SystemEntry) render(r Renderer) string {
	return r.styles.ActionHints.Render(hangingIndent(e.Content, 2))
}

// hangingIndent prefixes every line after the first with `width` spaces, so
// multi-line entry content aligns with the first line's content (after the
// leading icon).
func hangingIndent(s string, width int) string {
	if !strings.Contains(s, "\n") {
		return s
	}
	pad := strings.Repeat(" ", width)
	lines := strings.Split(s, "\n")
	for i := 1; i < len(lines); i++ {
		lines[i] = pad + lines[i]
	}
	return strings.Join(lines, "\n")
}

func renderMarkdown(content string, gr *glamour.TermRenderer) string {
	if gr == nil {
		return content
	}
	rendered, err := gr.Render(content)
	if err != nil {
		return content
	}
	return strings.TrimRight(rendered, "\n")
}
