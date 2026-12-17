package theme

import "strings"

// DefaultName is the theme a new install starts on: the terminal's own
// colours.
const DefaultName = "terminal"

// Color is a light/dark pair: hex ("#7aa2f7") or an ANSI colour number
// ("4"). The concrete colour is chosen at render time via lipgloss.LightDark
// once the terminal background is known, so this package stays free of any
// lipgloss dependency. An empty value means the terminal's default.
type Color struct {
	Light string
	Dark  string
}

// Palette defines the colour roles used by the TUIs and by rendered
// replies.
type Palette struct {
	Name    string
	Label   string
	Accent  Color
	Border  Color
	Muted   Color
	Success Color
	Error   Color

	Markdown Markdown
	Syntax   Syntax
}

// Markdown colours the parts of a reply that are not plain text.
type Markdown struct {
	Heading Color
	Link    Color
	Code    Color // inline code
	Quote   Color
}

// Syntax colours code blocks.
type Syntax struct {
	Text        Color
	Keyword     Color
	String      Color
	Number      Color
	Comment     Color
	Function    Color
	Type        Color
	Operator    Color
	Punctuation Color
}

// variant is one side (light or dark) of a theme, by role.
type variant struct {
	text, muted, border, accent, success, errc string
	link, code                                 string
	keyword, str, number, function, typ, op    string
}

// pair builds a palette from its light and dark variants. Headings take the
// accent; quotes, comments and punctuation the muted colour.
func pair(name, label string, light, dark variant) Palette {
	c := func(f func(variant) string) Color { return Color{Light: f(light), Dark: f(dark)} }
	muted := c(func(v variant) string { return v.muted })
	accent := c(func(v variant) string { return v.accent })
	return Palette{
		Name:    name,
		Label:   label,
		Accent:  accent,
		Border:  c(func(v variant) string { return v.border }),
		Muted:   muted,
		Success: c(func(v variant) string { return v.success }),
		Error:   c(func(v variant) string { return v.errc }),
		Markdown: Markdown{
			Heading: accent,
			Link:    c(func(v variant) string { return v.link }),
			Code:    c(func(v variant) string { return v.code }),
			Quote:   muted,
		},
		Syntax: Syntax{
			Text:        c(func(v variant) string { return v.text }),
			Keyword:     c(func(v variant) string { return v.keyword }),
			String:      c(func(v variant) string { return v.str }),
			Number:      c(func(v variant) string { return v.number }),
			Comment:     muted,
			Function:    c(func(v variant) string { return v.function }),
			Type:        c(func(v variant) string { return v.typ }),
			Operator:    c(func(v variant) string { return v.op }),
			Punctuation: muted,
		},
	}
}

// Values come from each project's published palette. Nord has no official
// light variant; its light side uses Nord's own Snow Storm and Polar Night.
// One Light's are converted from the HSL in Atom's one-light-syntax.
var palettes = []Palette{
	// ANSI colour numbers, so the theme follows the terminal's palette.
	func() Palette {
		ansi := variant{
			muted: "8", border: "8", accent: "4", success: "2", errc: "1",
			link: "4", code: "3",
			keyword: "5", str: "2", number: "3", function: "4", typ: "6", op: "6",
		}
		return pair(DefaultName, "Terminal", ansi, ansi)
	}(),
	pair("catppuccin", "Catppuccin",
		variant{ // Latte
			text: "#4c4f69", muted: "#8c8fa1", border: "#bcc0cc", accent: "#8839ef", success: "#40a02b", errc: "#d20f39",
			link: "#1e66f5", code: "#fe640b",
			keyword: "#8839ef", str: "#40a02b", number: "#fe640b", function: "#1e66f5", typ: "#df8e1d", op: "#04a5e5",
		},
		variant{ // Mocha
			text: "#cdd6f4", muted: "#7f849c", border: "#45475a", accent: "#cba6f7", success: "#a6e3a1", errc: "#f38ba8",
			link: "#89b4fa", code: "#fab387",
			keyword: "#cba6f7", str: "#a6e3a1", number: "#fab387", function: "#89b4fa", typ: "#f9e2af", op: "#89dceb",
		}),
	pair("tokyo-night", "Tokyo Night",
		variant{ // Day
			text: "#3760bf", muted: "#8990b3", border: "#c4c8da", accent: "#2e7de9", success: "#587539", errc: "#f52a65",
			link: "#007197", code: "#b15c00",
			keyword: "#9854f1", str: "#587539", number: "#b15c00", function: "#2e7de9", typ: "#8c6c3e", op: "#007197",
		},
		variant{ // Night
			text: "#c0caf5", muted: "#565f89", border: "#3b4261", accent: "#7aa2f7", success: "#9ece6a", errc: "#f7768e",
			link: "#7dcfff", code: "#ff9e64",
			keyword: "#bb9af7", str: "#9ece6a", number: "#ff9e64", function: "#7aa2f7", typ: "#e0af68", op: "#7dcfff",
		}),
	pair("gruvbox", "Gruvbox",
		variant{ // light, faded accents
			text: "#3c3836", muted: "#928374", border: "#d5c4a1", accent: "#af3a03", success: "#79740e", errc: "#9d0006",
			link: "#076678", code: "#427b58",
			keyword: "#9d0006", str: "#79740e", number: "#8f3f71", function: "#b57614", typ: "#427b58", op: "#af3a03",
		},
		variant{ // dark, bright accents
			text: "#ebdbb2", muted: "#928374", border: "#504945", accent: "#fe8019", success: "#b8bb26", errc: "#fb4934",
			link: "#83a598", code: "#8ec07c",
			keyword: "#fb4934", str: "#b8bb26", number: "#d3869b", function: "#fabd2f", typ: "#8ec07c", op: "#fe8019",
		}),
	pair("rose-pine", "Rosé Pine",
		variant{ // Dawn
			text: "#464261", muted: "#9893a5", border: "#dfdad9", accent: "#907aa9", success: "#56949f", errc: "#b4637a",
			link: "#d7827e", code: "#ea9d34",
			keyword: "#286983", str: "#ea9d34", number: "#d7827e", function: "#d7827e", typ: "#56949f", op: "#797593",
		},
		variant{ // Main
			text: "#e0def4", muted: "#6e6a86", border: "#403d52", accent: "#c4a7e7", success: "#9ccfd8", errc: "#eb6f92",
			link: "#ebbcba", code: "#f6c177",
			keyword: "#31748f", str: "#f6c177", number: "#ebbcba", function: "#ebbcba", typ: "#9ccfd8", op: "#908caa",
		}),
	pair("solarized", "Solarized",
		variant{ // light
			text: "#657b83", muted: "#93a1a1", border: "#eee8d5", accent: "#268bd2", success: "#859900", errc: "#dc322f",
			link: "#6c71c4", code: "#cb4b16",
			keyword: "#859900", str: "#2aa198", number: "#d33682", function: "#268bd2", typ: "#b58900", op: "#cb4b16",
		},
		variant{ // dark
			text: "#839496", muted: "#586e75", border: "#073642", accent: "#268bd2", success: "#859900", errc: "#dc322f",
			link: "#6c71c4", code: "#cb4b16",
			keyword: "#859900", str: "#2aa198", number: "#d33682", function: "#268bd2", typ: "#b58900", op: "#cb4b16",
		}),
	pair("one", "One",
		variant{ // One Light
			text: "#383a42", muted: "#a0a1a7", border: "#d3d3d4", accent: "#4078f2", success: "#50a14f", errc: "#e45649",
			link: "#0184bc", code: "#b76b01",
			keyword: "#a626a4", str: "#50a14f", number: "#b76b01", function: "#4078f2", typ: "#cb7701", op: "#0184bc",
		},
		variant{ // One Dark
			text: "#abb2bf", muted: "#5c6370", border: "#4b5263", accent: "#61afef", success: "#98c379", errc: "#e06c75",
			link: "#56b6c2", code: "#d19a66",
			keyword: "#c678dd", str: "#98c379", number: "#d19a66", function: "#61afef", typ: "#e5c07b", op: "#56b6c2",
		}),
	pair("nord", "Nord",
		variant{ // Snow Storm background, Polar Night text
			text: "#2e3440", muted: "#4c566a", border: "#d8dee9", accent: "#5e81ac", success: "#a3be8c", errc: "#bf616a",
			link: "#5e81ac", code: "#d08770",
			keyword: "#81a1c1", str: "#a3be8c", number: "#b48ead", function: "#5e81ac", typ: "#8fbcbb", op: "#81a1c1",
		},
		variant{
			text: "#d8dee9", muted: "#4c566a", border: "#434c5e", accent: "#88c0d0", success: "#a3be8c", errc: "#bf616a",
			link: "#88c0d0", code: "#8fbcbb",
			keyword: "#81a1c1", str: "#a3be8c", number: "#b48ead", function: "#88c0d0", typ: "#8fbcbb", op: "#81a1c1",
		}),
	pair("dracula", "Dracula",
		variant{ // Alucard
			text: "#1f1f1f", muted: "#6c664b", border: "#cfcfde", accent: "#644ac9", success: "#14710a", errc: "#cb3a2a",
			link: "#036a96", code: "#a34d14",
			keyword: "#a3144d", str: "#846e15", number: "#644ac9", function: "#14710a", typ: "#036a96", op: "#a3144d",
		},
		variant{
			text: "#f8f8f2", muted: "#6272a4", border: "#44475a", accent: "#bd93f9", success: "#50fa7b", errc: "#ff5555",
			link: "#8be9fd", code: "#ffb86c",
			keyword: "#ff79c6", str: "#f1fa8c", number: "#bd93f9", function: "#50fa7b", typ: "#8be9fd", op: "#ff79c6",
		}),
	pair("kanagawa", "Kanagawa",
		variant{ // Lotus
			text: "#545464", muted: "#8a8980", border: "#716e61", accent: "#4d699b", success: "#6f894e", errc: "#e82424",
			link: "#4e8ca2", code: "#597b75",
			keyword: "#624c83", str: "#6f894e", number: "#b35b79", function: "#4d699b", typ: "#597b75", op: "#836f4a",
		},
		variant{ // Wave
			text: "#dcd7ba", muted: "#727169", border: "#54546d", accent: "#7e9cd8", success: "#98bb6c", errc: "#e82424",
			link: "#9cabca", code: "#7aa89f",
			keyword: "#957fb8", str: "#98bb6c", number: "#d27e99", function: "#7e9cd8", typ: "#7aa89f", op: "#c0a36e",
		}),
	pair("everforest", "Everforest",
		variant{ // light, medium
			text: "#5c6a72", muted: "#939f91", border: "#e6e2cc", accent: "#8da101", success: "#8da101", errc: "#f85552",
			link: "#3a94c5", code: "#f57d26",
			keyword: "#f85552", str: "#35a77c", number: "#df69ba", function: "#8da101", typ: "#dfa000", op: "#f57d26",
		},
		variant{ // dark, medium
			text: "#d3c6aa", muted: "#859289", border: "#475258", accent: "#a7c080", success: "#a7c080", errc: "#e67e80",
			link: "#7fbbb3", code: "#e69875",
			keyword: "#e67e80", str: "#83c092", number: "#d699b6", function: "#a7c080", typ: "#dbbc7f", op: "#e69875",
		}),
	pair("nightfox", "Nightfox",
		variant{ // Dayfox
			text: "#3d2b5a", muted: "#837a72", border: "#d3c7bb", accent: "#2848a9", success: "#396847", errc: "#a5222f",
			link: "#287980", code: "#955f61",
			keyword: "#6e33ce", str: "#396847", number: "#955f61", function: "#2848a9", typ: "#ac5402", op: "#643f61",
		},
		variant{ // Nightfox
			text: "#cdcecf", muted: "#738091", border: "#39506d", accent: "#719cd6", success: "#81b29a", errc: "#c94f6d",
			link: "#63cdcf", code: "#f4a261",
			keyword: "#9d79d6", str: "#81b29a", number: "#f4a261", function: "#719cd6", typ: "#dbc074", op: "#aeafb0",
		}),
	pair("github", "GitHub",
		variant{ // Primer light
			text: "#1f2328", muted: "#59636e", border: "#d1d9e0", accent: "#0969da", success: "#1a7f37", errc: "#d1242f",
			link: "#0969da", code: "#0550ae",
			keyword: "#cf222e", str: "#0a3069", number: "#0550ae", function: "#6639ba", typ: "#953800", op: "#1f2328",
		},
		variant{ // Primer dark
			text: "#f0f6fc", muted: "#9198a1", border: "#3d444d", accent: "#4493f8", success: "#3fb950", errc: "#f85149",
			link: "#4493f8", code: "#79c0ff",
			keyword: "#ff7b72", str: "#a5d6ff", number: "#79c0ff", function: "#d2a8ff", typ: "#ffa657", op: "#f0f6fc",
		}),
}

func Normalize(name string) string {
	name = strings.TrimSpace(strings.ToLower(name))
	if name == "" {
		return DefaultName
	}
	return name
}

func IsValid(name string) bool {
	name = Normalize(name)
	for _, p := range palettes {
		if p.Name == name {
			return true
		}
	}
	return false
}

func Names() []string {
	names := make([]string, 0, len(palettes))
	for _, p := range palettes {
		names = append(names, p.Name)
	}
	return names
}

func Label(name string) string {
	return Get(name).Label
}

func Get(name string) Palette {
	name = Normalize(name)
	for _, p := range palettes {
		if p.Name == name {
			return p
		}
	}
	return palettes[0]
}

func All() []Palette {
	out := make([]Palette, len(palettes))
	copy(out, palettes)
	return out
}
