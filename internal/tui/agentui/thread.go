package agentui

import (
	"fmt"
	"strings"

	"charm.land/glamour/v2"
	"charm.land/lipgloss/v2"

	"github.com/matteo-psnt/termwise/internal/theme"
	"github.com/matteo-psnt/termwise/internal/tty"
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
	// Wrap to the viewport. WithWordWrap(0) disables wrapping entirely, which
	// left every paragraph longer than the pane clipped mid-word at the right
	// edge — the text was not just unwrapped, it was gone. Width is 0 before the
	// first WindowSizeMsg; glamour treats that as "no wrapping", which is the
	// right behaviour until the real width arrives and the renderer is rebuilt.
	gr, _ := look.NewMarkdown(hasDarkBg, palette, width)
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
			if gapBefore(entries[i-1], e) {
				b.WriteString("\n")
			}
		}
		b.WriteString(cache.render(r, i, e))
	}
	if cache != nil && len(cache.entries) > len(entries) {
		cache.entries = cache.entries[:len(entries)]
	}
	return b.String()
}

// gapBefore reports whether a blank row separates e from the entry before
// it: around your messages, between tool calls, and before a reply or a
// proposed command that follows the work that led to it.
func gapBefore(prev, e ThreadEntry) bool {
	if _, ok := prev.(UserEntry); ok {
		return true
	}
	switch e.(type) {
	case UserEntry, ToolEntry:
		return true
	case AssistantEntry, CommandEntry:
		switch prev.(type) {
		case ToolEntry:
			return true
		}
	}
	return false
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

// threadGutter is the width every thread entry is indented by — the "› " or
// "• " symbol and the hanging indent that lines continuation up under it. Wrap
// width has to account for it or wrapped lines overrun the pane by exactly this
// much.
const threadGutter = 2

// UserEntry is a message typed by the user.
type UserEntry struct{ Content string }

// It sits on a shaded band the width of the thread, wrapped to fit. The
// mark and the text are styled apart, each on the band's background: a
// style's reset would otherwise clear the band for the rest of the row.
func (e UserEntry) render(r Renderer) string {
	text := tty.VisibleControls(e.Content)
	band := r.styles.UserBand
	mark := r.styles.UserSymbol.Background(band.GetBackground())
	if r.width > 0 {
		text = lipgloss.Wrap(text, r.width, "")
		band = band.Width(r.width)
	}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		prefix := "  "
		if i == 0 {
			prefix = "› "
		}
		lines[i] = mark.Render(prefix) + band.Render(l)
	}
	return strings.Join(lines, "\n")
}

// AssistantEntry is text output from the model (direct or via the respond tool).
type AssistantEntry struct{ Content string }

func (e AssistantEntry) render(r Renderer) string {
	text := strings.TrimLeft(renderMarkdown(tty.VisibleControls(e.Content), r.glamour), "\n")
	return "  " + hangingIndent(text, 2)
}

// ToolEntry is one tool call, drawn as Claude Code does: the call, then
// its result nested under a corner.
//
//	⏺ Bash(go test ./...)
//	  ⎿  ok  github.com/…/agentui  0.9s
//	     … +4 lines
//
// The mark is dim while the call runs, then green, or red on an error.
type ToolEntry struct {
	ID      string // the call's ID, so its result finds its row
	Name    string // e.g. "bash"
	Detail  string // e.g. the command or path
	Done    bool
	Output  string
	IsError bool
	// Stopped means the turn ended before the call did: no result to show.
	Stopped bool
}

// maxDisplayLines is how many lines of a shell command's output show.
const maxDisplayLines = 3

const (
	resultCorner = "  ⎿  "
	resultIndent = "     "
)

func (e ToolEntry) render(r Renderer) string {
	mark := r.styles.ToolCall.Render("⏺ ")
	switch {
	case e.Done && e.IsError:
		mark = r.styles.Error.Render("⏺ ")
	case e.Done && !e.Stopped:
		mark = r.styles.ToolDone.Render("⏺ ")
	}
	call := mark + lipgloss.NewStyle().Bold(true).Render(upperFirst(e.Name))
	if detail := firstLine(tty.VisibleControls(e.Detail)); detail != "" {
		call += "(" + detail + ")"
	}
	if !e.Done {
		return call
	}
	dim := r.styles.ToolOutput
	if e.Stopped {
		return call + "\n" + r.styles.ToolCall.Render(resultCorner) + dim.Render("Interrupted")
	}
	output := strings.TrimRight(tty.VisibleControls(e.Output), "\n")
	var lines []string
	switch {
	case e.Name == "bash":
		if output == "" {
			lines = []string{"(No output)"}
			break
		}
		lines = strings.Split(output, "\n")
		if more := len(lines) - maxDisplayLines; more > 0 {
			lines = append(lines[:maxDisplayLines], fmt.Sprintf("… +%d lines", more))
		}
	case e.IsError:
		lines = []string{firstLine(strings.TrimPrefix(output, "error: "))}
	default:
		if sum := toolSummary(e.Name, output); sum != "" {
			lines = []string{sum}
		}
	}
	if len(lines) == 0 {
		return call
	}
	style := dim
	if e.IsError {
		style = r.styles.Error
	}
	out := call
	for i, l := range lines {
		prefix := resultIndent
		if i == 0 {
			prefix = r.styles.ToolCall.Render(resultCorner)
		}
		out += "\n" + prefix + style.Render(l)
	}
	return out
}

// toolSummary is the short outcome after a finished call: how much it read
// or found.
func toolSummary(tool, output string) string {
	if output == "" {
		return ""
	}
	lines := strings.Split(output, "\n")
	switch tool {
	case "read":
		n := 0
		for _, l := range lines {
			if !strings.HasPrefix(l, "[") {
				n++
			}
		}
		return "Read " + plural(n, "line")
	case "grep", "glob":
		first := lines[0]
		switch {
		case strings.HasPrefix(first, "No "):
			return strings.TrimSuffix(first, ".")
		case strings.HasPrefix(first, "Found "):
			return first
		}
		// Content mode: one line a match, then perhaps a total.
		for _, l := range lines {
			var n int
			if _, err := fmt.Sscanf(strings.TrimSpace(l), "Found %d total", &n); err == nil {
				return "Found " + plural(n, "match")
			}
		}
		n := 0
		for _, l := range lines {
			if l != "" && l != "--" && !strings.HasPrefix(l, "(") && !strings.HasPrefix(l, "[") {
				n++
			}
		}
		return "Found " + plural(n, "match")
	}
	return ""
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	if strings.HasSuffix(noun, "ch") {
		return fmt.Sprintf("%d %ses", n, noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// CommandEntry shows a shell command the model wants to push to the shell buffer.
type CommandEntry struct{ Content string }

func (e CommandEntry) render(r Renderer) string {
	return "  $ " + r.styles.Command.Render(hangingIndent(tty.VisibleControls(e.Content), 4))
}

// ErrorEntry shows an inline error message.
type ErrorEntry struct{ Content string }

func (e ErrorEntry) render(r Renderer) string {
	return r.styles.Error.Render("Error: " + hangingIndent(tty.VisibleControls(e.Content), 2))
}

// SystemEntry is an informational message from termwise itself
// (e.g. /help output).
type SystemEntry struct{ Content string }

func (e SystemEntry) render(r Renderer) string {
	return r.styles.ActionHints.Render(hangingIndent(tty.VisibleControls(e.Content), 2))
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
