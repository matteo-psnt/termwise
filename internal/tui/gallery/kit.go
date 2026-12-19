package gallery

import (
	"image/color"
	"strings"
	"time"

	"charm.land/glamour/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/matteo-psnt/termwise/internal/theme"
	"github.com/matteo-psnt/termwise/internal/tui/look"
)

// kit is one theme resolved for drawing, plus the moment being drawn.
type kit struct {
	dark                         bool
	accent, border, muted, ok, e color.Color
	band                         color.Color // a faint shade for user turns
	p                            theme.Palette
	t                            time.Duration // time on the working screen
	ind                          indicators    // design E's marks
}

func newKit(dark bool, p theme.Palette) kit {
	ld := lipgloss.LightDark(dark)
	res := func(c theme.Color) color.Color { return ld(lipgloss.Color(c.Light), lipgloss.Color(c.Dark)) }
	return kit{
		dark: dark, p: p,
		accent: res(p.Accent), border: res(p.Border), muted: res(p.Muted), ok: res(p.Success), e: res(p.Error),
		band: ld(lipgloss.Color("254"), lipgloss.Color("236")),
		ind:  indicatorSets[0],
	}
}

func (kit) fg(c color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }
func (k kit) acc(s string) string           { return k.fg(k.accent).Render(s) }
func (k kit) dim(s string) string           { return k.fg(k.muted).Render(s) }
func (kit) faint(s string) string           { return lipgloss.NewStyle().Faint(true).Render(s) }
func (k kit) okc(s string) string           { return k.fg(k.ok).Render(s) }
func (kit) bold(s string) string            { return lipgloss.NewStyle().Bold(true).Render(s) }
func (kit) italic(s string) string          { return lipgloss.NewStyle().Italic(true).Faint(true).Render(s) }
func (k kit) rule(w int) string             { return k.fg(k.border).Render(strings.Repeat("─", max(w, 0))) }

// shaded fills a full-width row with the band colour.
func (k kit) shaded(s string, w int) string {
	return lipgloss.NewStyle().Background(k.band).Width(w).Render(s)
}

// spin is the spinner frame for the current moment.
func (k kit) spin() string {
	frames, every := []string{"⣾", "⣽", "⣻", "⢿", "⡿", "⣟", "⣯", "⣷"}, 100*time.Millisecond
	if k.ind.spin != nil {
		frames, every = k.ind.spin, k.ind.every
	}
	return frames[int(k.t/every)%len(frames)]
}

// secs is how long the turn on the working screen has been running.
func (k kit) secs() int { return 4 + int(k.t.Seconds()) }

// thinkingSoFar is the reasoning streamed so far, looping.
func (k kit) thinkingSoFar() string {
	n := int(k.t.Seconds()*45) % (len(fxThinking) + 60)
	return fxThinking[:min(n, len(fxThinking))]
}

// markdown renders the answer the way the thread does.
func (k kit) markdown(md string, w int) []string { //nolint:unparam // one fixture today
	r, err := look.NewMarkdown(k.dark, k.p, w)
	if err != nil {
		return strings.Split(md, "\n")
	}
	out, err := r.Render(md)
	if err != nil {
		return strings.Split(md, "\n")
	}
	return trimBlank(strings.Split(strings.TrimRight(out, "\n"), "\n"))
}

var _ = glamour.WithWordWrap // keep the import honest if look changes

// wrap breaks plain text to w columns.
func wrap(s string, w int) []string {
	return strings.Split(lipgloss.NewStyle().Width(w).Render(s), "\n")
}

// indent prefixes every line; the first gets first, the rest rest.
func indent(lines []string, first, rest string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		if i == 0 {
			out[i] = first + l
		} else {
			out[i] = rest + l
		}
	}
	return out
}

func trimBlank(lines []string) []string {
	for len(lines) > 0 && strings.TrimSpace(ansi.Strip(lines[0])) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(ansi.Strip(lines[len(lines)-1])) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// frame stacks the transcript at the top and the chrome at the bottom in h
// rows, as the inline TUI does, dropping the oldest transcript rows first.
func frame(top, bottom []string, w, h int) string {
	fill := h - len(top) - len(bottom)
	if fill < 0 {
		top = top[min(-fill, len(top)):]
		fill = 0
	}
	rows := append(append(append([]string{}, top...), make([]string, fill)...), bottom...)
	for i, r := range rows {
		rows[i] = ansi.Truncate(r, w, "…")
	}
	return strings.Join(rows, "\n")
}
