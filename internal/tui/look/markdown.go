package look

import (
	"strconv"
	"strings"
	"sync"

	"charm.land/glamour/v2"
	"charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	"github.com/alecthomas/chroma/v2"
	chromastyles "github.com/alecthomas/chroma/v2/styles"

	"github.com/matteo-psnt/termwise/internal/theme"
)

// NewMarkdown returns a renderer for replies in the palette's colours,
// wrapping at width (0 does not wrap).
func NewMarkdown(dark bool, p theme.Palette, width int) (*glamour.TermRenderer, error) {
	return glamour.NewTermRenderer(
		glamour.WithStyles(markdownStyle(dark, p)),
		glamour.WithChromaFormatter(chromaFormatter(p)),
		glamour.WithWordWrap(width),
	)
}

// markdownStyle is glamour's stock style for the background, recoloured
// from the palette.
func markdownStyle(dark bool, p theme.Palette) ansi.StyleConfig {
	cfg := styles.LightStyleConfig
	if dark {
		cfg = styles.DarkStyleConfig
	}
	pick := func(c theme.Color) *string {
		v := c.Light
		if dark {
			v = c.Dark
		}
		if v == "" {
			return nil
		}
		return &v
	}
	yes := true
	var zero uint
	cfg.Document.Margin = &zero

	// The stock headings prefix H2-H6 with their literal markdown ("## "),
	// which shows as punctuation, and set H1 on a coloured block. All take
	// the heading colour; weight separates the levels.
	md := p.Markdown
	cfg.Heading.Color = pick(md.Heading)
	cfg.H1 = ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{Color: pick(md.Heading), Bold: &yes}}
	for _, h := range []*ansi.StyleBlock{&cfg.H2, &cfg.H3, &cfg.H4, &cfg.H5, &cfg.H6} {
		h.Prefix = ""
		h.Color = nil
	}
	cfg.Link.Color = pick(md.Link)
	cfg.LinkText.Color = pick(md.Link)
	cfg.Code.Color = pick(md.Code)
	cfg.Code.BackgroundColor = nil
	cfg.BlockQuote.Color = pick(md.Quote)
	cfg.HorizontalRule.Color = pick(p.Border)

	cfg.CodeBlock.Color = pick(p.Syntax.Text)
	cfg.CodeBlock.Chroma = nil
	cfg.CodeBlock.Theme = registerChroma(dark, p)
	return cfg
}

// chromaFormatter keeps the terminal theme on the terminal's 16 colours and
// gives the others their exact colours.
func chromaFormatter(p theme.Palette) string {
	if p.Name == theme.DefaultName {
		return "terminal16"
	}
	return "terminal16m"
}

var chromaMu sync.Mutex

// registerChroma registers the palette's code colours as a Chroma style,
// once per palette and background, and returns its name. Glamour's own
// Chroma setting registers a single style for the life of the process, so a
// theme change would never reach code blocks.
func registerChroma(dark bool, p theme.Palette) string {
	side := "light"
	if dark {
		side = "dark"
	}
	name := "termwise-" + p.Name + "-" + side
	chromaMu.Lock()
	defer chromaMu.Unlock()
	if _, ok := chromastyles.Registry[name]; ok {
		return name
	}
	pick := func(c theme.Color, extra ...string) string {
		v := c.Light
		if dark {
			v = c.Dark
		}
		return strings.Join(append([]string{chromaColour(v)}, extra...), " ")
	}
	s := p.Syntax
	chromastyles.Register(chroma.MustNewStyle(name, chroma.StyleEntries{
		chroma.Text:                pick(s.Text),
		chroma.Error:               pick(p.Error),
		chroma.Comment:             pick(s.Comment, "italic"),
		chroma.CommentPreproc:      pick(s.Keyword),
		chroma.Keyword:             pick(s.Keyword),
		chroma.KeywordType:         pick(s.Type),
		chroma.Operator:            pick(s.Operator),
		chroma.Punctuation:         pick(s.Punctuation),
		chroma.Name:                pick(s.Text),
		chroma.NameBuiltin:         pick(s.Function),
		chroma.NameTag:             pick(s.Keyword),
		chroma.NameAttribute:       pick(s.Function),
		chroma.NameClass:           pick(s.Type),
		chroma.NameConstant:        pick(s.Number),
		chroma.NameDecorator:       pick(s.Function),
		chroma.NameException:       pick(p.Error),
		chroma.NameFunction:        pick(s.Function),
		chroma.Literal:             pick(s.String),
		chroma.LiteralNumber:       pick(s.Number),
		chroma.LiteralString:       pick(s.String),
		chroma.LiteralStringEscape: pick(s.Operator),
		chroma.GenericDeleted:      pick(p.Error),
		chroma.GenericInserted:     pick(p.Success),
		chroma.GenericEmph:         "italic",
		chroma.GenericStrong:       "bold",
		chroma.GenericSubheading:   pick(p.Muted),
	}))
	return name
}

// ansiNames are Chroma's names for the 16 ANSI colours, by number.
var ansiNames = [16]string{
	"#ansiblack", "#ansidarkred", "#ansidarkgreen", "#ansibrown",
	"#ansidarkblue", "#ansipurple", "#ansiteal", "#ansilightgray",
	"#ansidarkgray", "#ansired", "#ansigreen", "#ansiyellow",
	"#ansiblue", "#ansifuchsia", "#ansiturquoise", "#ansiwhite",
}

// chromaColour turns a palette colour into Chroma's spelling: hex stays,
// an ANSI number becomes its name, empty stays empty.
func chromaColour(v string) string {
	if n, err := strconv.Atoi(v); err == nil && n >= 0 && n < len(ansiNames) {
		return ansiNames[n]
	}
	return v
}
