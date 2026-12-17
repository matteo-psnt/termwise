package gallery

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/theme"
)

// Every part keeps the interaction picked from the first gallery; the look
// draws it. Keys are the same in every look.
//
// One convention throughout: enter saves as the default, s applies to this
// session only.

// ── Model: short list first, the full list behind it (picked: Model F) ──

type modelPart struct {
	short, full []fxEntry
	inFull      bool
	c           cursor
}

func newModelPart() variant {
	v := modelPart{full: fxConfiguredModels()}
	for _, key := range fxRecent {
		if e, ok := fxFind(key); ok {
			v.short = append(v.short, e)
		}
	}
	v.c = cursor{n: len(v.short) + 1}
	return v
}

func (v modelPart) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return v, nil, nil
	}
	if c, moved := navKey(v.c, key, true); moved {
		v.c = c
		return v, nil, nil
	}
	switch s := key.String(); s {
	case "esc":
		if v.inFull {
			v.inFull = false
			v.c = cursor{n: len(v.short) + 1, pos: len(v.short)}
			return v, nil, nil
		}
		return v, nil, done("cancelled")
	case "enter":
		return v.choose(v.c.pos, " (saved as default)")
	case "s":
		return v.choose(v.c.pos, " (this session only)")
	default:
		if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= min(9, v.c.n) {
			return v.choose(n-1, " (saved as default)")
		}
	}
	return v, nil, nil
}

func (v modelPart) choose(i int, where string) (variant, tea.Cmd, *outcome) {
	if v.inFull {
		return v, nil, done("model: " + v.full[i].key() + where)
	}
	if i == len(v.short) {
		v.inFull = true
		v.c = cursor{n: len(v.full), height: 10}
		for j, e := range v.full {
			if e.current() {
				v.c.pos = j
			}
		}
		v.c = v.c.scroll()
		return v, nil, nil
	}
	return v, nil, done("model: " + v.short[i].key() + where)
}

func (v modelPart) view(k kit, l look, w, h int) string {
	in := l.inner(w)
	if v.inFull {
		c := fit(v.c, l.rows(h))
		from, to := c.window()
		var items []item
		for _, e := range v.full[from:to] {
			items = append(items, item{title: e.M.Name, badge: e.P.Display, current: e.current()})
		}
		return l.frame(k, w, panel{
			title: "All models",
			body:  l.list(k, items, c.pos-from, from, c.n, in),
			hints: []string{"enter", "use as default", "s", "use for this session"},
		})
	}
	var items []item
	for _, e := range v.short {
		desc := strings.Join(nonEmpty(e.P.Display, ctxLabel(e.M.ContextWindow)+" context", priceLabel(e.M.Pricing)), " · ")
		items = append(items, item{title: e.M.Name, desc: desc, current: e.current()})
	}
	items = append(items, item{title: "Choose another model…"})
	return l.frame(k, w, panel{
		title: "Model",
		body:  l.list(k, items, v.c.pos, 0, len(items), in),
		hints: []string{"enter", "use as default", "s", "use for this session"},
	})
}

// ── Setup: numbered ways in, with what each costs (picked: Setup C) ──

type setupPart struct {
	f       setupFlow
	inOther bool
}

var setupTop = []string{"chatgpt", "anthropic", "openai"}

func newSetupPart() variant {
	f := newSetupFlow(func(p fxProvider) []method {
		switch p.Auth {
		case "login":
			return []method{{id: "login"}}
		case "none":
			return []method{{id: "url"}}
		}
		return []method{{id: "keychain"}}
	})
	return setupPart{f: f}.list(false)
}

// list swaps between the main ways in and the "Other providers" list.
func (v setupPart) list(other bool) setupPart {
	var out []fxProvider
	for _, p := range fxProviders() {
		if other && !slices.Contains(setupTop, p.Name) {
			out = append(out, p)
		}
	}
	for _, n := range setupTop {
		for _, p := range fxProviders() {
			if !other && p.Name == n {
				out = append(out, p)
			}
		}
	}
	if !other {
		out = append(out, fxProvider{Name: "other", Display: "Other providers"})
	}
	v.inOther = other
	v.f.provs = out
	v.f.pc = cursor{n: len(out)}
	return v
}

func (v setupPart) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	key, isKey := msg.(tea.KeyPressMsg)
	if isKey && v.f.step == stepProvider {
		s := key.String()
		if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= len(v.f.provs) {
			v.f.pc.pos = n - 1
			s = "enter"
		}
		switch {
		case s == "enter" && v.f.provs[v.f.pc.pos].Name == "other":
			return v.list(true), nil, nil
		case s == "esc" && v.inOther:
			return v.list(false), nil, nil
		case s == "enter":
			f, cmd := v.f.pickProvider(v.f.provs[v.f.pc.pos])
			v.f = f
			return v, cmd, nil
		}
	}
	// Enter on an empty field uses the key found in the environment.
	if isKey && key.String() == "enter" && v.f.step == stepValue && v.f.in.value == "" && v.f.prov.State == "env" {
		v.f.method = method{id: "env"}
		v.f.in.value = "$" + v.f.prov.EnvVar
		f, cmd := v.f.submit()
		v.f = f
		return v, cmd, nil
	}
	f, cmd, out := v.f.handle(msg)
	v.f = f
	return v, cmd, out
}

func (v setupPart) view(k kit, l look, w, _ int) string {
	f := v.f
	in := l.inner(w)
	if f.step == stepProvider {
		var items []item
		for _, p := range f.provs {
			title, desc := setupText(p)
			it := item{title: title, desc: desc}
			if p.configured() {
				it.badge = stateLine(p)
			}
			items = append(items, it)
		}
		p := panel{title: "Connect a provider"}
		if v.inOther {
			p.title = "Other providers"
		}
		p.body = l.list(k, items, f.pc.pos, 0, len(items), in)
		return l.frame(k, w, p)
	}
	if f.method.id == "login" {
		return v.signInView(k, l, w)
	}
	var body []string
	if f.prov.State == "env" && f.step == stepValue {
		body = append(body, state(k, stOK, "Found "+f.prov.EnvVar, ""), "")
	}
	label, ph := "API key", "Paste your API key"
	if f.method.id == "url" {
		label, ph = "Server URL", "http://localhost:11434/v1"
	}
	body = append(body, l.field(k, label, f.in, ph, f.step == stepValue, in)...)
	var hints []string
	if f.prov.State == "env" && f.in.value == "" {
		hints = []string{"enter", "use " + f.prov.EnvVar}
	}
	switch {
	case f.step == stepVerify:
		body = append(body, "", state(k, stBusy, "Checking with "+f.prov.Display+"…", f.spinner()))
	case f.step == stepDone:
		where := "saved in the Keychain"
		if f.method.id == "env" {
			where = "reads $" + f.prov.EnvVar
		}
		body = append(body, "", state(k, stOK, "Connected · "+where, ""))
	case f.err != "":
		body = append(body, "", state(k, stErr, f.err, ""))
	}
	return l.frame(k, w, panel{title: "Connect " + f.prov.Display, body: body, hints: hints})
}

func (v setupPart) signInView(k kit, l look, w int) string {
	f := v.f
	in := l.inner(w)
	link := k.Accent.Underline(true).Render(truncate(fakeURL, in))
	switch f.step {
	case stepDone:
		return l.frame(k, w, panel{title: "Sign in with ChatGPT",
			body: []string{state(k, stOK, "Signed in", "")}})
	case stepVerify:
		return l.frame(k, w, panel{title: "Sign in with ChatGPT",
			body:  []string{state(k, stBusy, "Waiting for the browser…", f.spinner()), "", link},
			hints: []string{"c", "copy link"}})
	}
	body := []string{link}
	if f.err != "" {
		body = append(body, "", state(k, stErr, f.err, ""))
	}
	return l.frame(k, w, panel{title: "Sign in with ChatGPT",
		body: body, hints: []string{"enter", "open browser", "c", "copy link"}})
}

func setupText(p fxProvider) (string, string) {
	switch p.Name {
	case "chatgpt":
		return "Sign in with ChatGPT", "Uses your Plus or Pro plan"
	case "anthropic":
		return "Anthropic API key", "Claude models"
	case "openai":
		return "OpenAI API key", "GPT models"
	case "other":
		return "Other providers", "OpenRouter, Groq, DeepSeek, Ollama"
	case "ollama":
		return "Ollama", "Runs on this machine"
	}
	return p.Display + " API key", ""
}

// ── Effort: one slider (picked: Effort B) ──

var effortLevels = []string{"low", "medium", "high", "xhigh", "max"}

type effortPart struct{ at int }

func newEffortPart() variant {
	return effortPart{at: max(slices.Index(effortLevels, fxCurrent.Effort), 0)}
}

func (v effortPart) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return v, nil, nil
	}
	switch s := key.String(); s {
	case "left", "h":
		v.at = max(v.at-1, 0)
	case "right", "l":
		v.at = min(v.at+1, len(effortLevels)-1)
	case "enter":
		return v, nil, done("effort: " + effortLevels[v.at] + " (saved as default)")
	case "s":
		return v, nil, done("effort: " + effortLevels[v.at] + " (this session only)")
	case "esc":
		return v, nil, done("cancelled")
	default:
		if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= len(effortLevels) {
			v.at = n - 1
		}
	}
	return v, nil, nil
}

func (v effortPart) view(k kit, l look, w, _ int) string {
	return l.frame(k, w, panel{
		title: "Effort",
		sub:   "Claude Haiku 5.5",
		body:  l.slider(k, effortLevels, v.at),
		hints: []string{"enter", "use as default", "s", "use for this session"},
	})
}

// ── Theme: search, the whole screen previews (picked: Theme C) ──

// previewer is a part that wants the whole gallery drawn in a theme while it
// is open.
type previewer interface{ previewTheme() string }

type themePart struct {
	search lineInput
	names  []string
	c      cursor
}

func newThemePart() variant { return themePart{}.refilter() }

func (v themePart) refilter() themePart {
	v.names = nil
	for _, n := range theme.Names() {
		if fuzzy(n+" "+theme.Get(n).Label, v.search.value) {
			v.names = append(v.names, n)
		}
	}
	v.c = cursor{n: len(v.names), height: 8}
	if v.search.value == "" {
		v.c.pos = max(slices.Index(v.names, currentTheme), 0)
	}
	v.c = v.c.scroll()
	return v
}

func (v themePart) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return v, nil, nil
	}
	if c, moved := navKey(v.c, key, true); moved {
		v.c = c
		return v, nil, nil
	}
	switch key.String() {
	case "enter":
		if len(v.names) > 0 {
			return v, nil, done("theme: " + v.names[v.c.pos])
		}
	case "esc":
		return v, nil, done("cancelled, theme put back")
	default:
		if s, changed := v.search.key(key); changed {
			v.search = s
			return v.refilter(), nil, nil
		}
	}
	return v, nil, nil
}

func (v themePart) previewTheme() string {
	if len(v.names) == 0 {
		return ""
	}
	return v.names[v.c.pos]
}

func (v themePart) view(k kit, l look, w, _ int) string {
	in := l.inner(w)
	// No search box: with a handful of themes it would outweigh the list.
	// Typing filters, and the filter shows once there is something in it.
	var body []string
	if v.search.value != "" {
		body = append(body, l.filter(k, v.search), "")
	}
	if len(v.names) == 0 {
		body = append(body, k.Faint.Render("No themes match."))
	} else {
		from, to := v.c.window()
		var items []item
		for _, n := range v.names[from:to] {
			items = append(items, item{title: theme.Get(n).Label, current: n == currentTheme})
		}
		body = append(body, l.list(k, items, v.c.pos-from, from, v.c.n, in)...)
	}
	return l.frame(k, w, panel{
		title: "Theme",
		body:  body,
		hints: []string{"type", "filter"},
	})
}

// ── Ask: numbered answers, type your own (picked: Ask B) ──

var (
	askQuestion = "Which file should the alias go in?"
	askOptions  = []string{"~/.zshrc", "~/.zprofile", "~/.config/zsh/aliases.zsh"}
)

type askPart struct {
	c     cursor
	other lineInput
}

func newAskPart() variant { return askPart{c: cursor{n: len(askOptions) + 2}} }

func (v askPart) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return v, nil, nil
	}
	typeRow := len(askOptions)
	if c, moved := navKey(v.c, key, false); moved {
		v.c = c
		return v, nil, nil
	}
	s := key.String()
	switch {
	case s == "esc", s == "enter" && v.c.pos == typeRow+1:
		return v, nil, done("answer: (skipped, the agent decides)")
	case s == "enter" && v.c.pos == typeRow:
		if v.other.value != "" {
			return v, nil, done("answer: " + v.other.value)
		}
	case s == "enter":
		return v, nil, done("answer: " + askOptions[v.c.pos])
	case v.c.pos == typeRow:
		v.other, _ = v.other.key(key)
	default:
		if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= len(askOptions) {
			return v, nil, done("answer: " + askOptions[n-1])
		}
		// Typing anywhere goes to the row you type into.
		if in, changed := v.other.key(key); changed {
			v.other = in
			v.c.pos = typeRow
		}
	}
	return v, nil, nil
}

func (v askPart) view(k kit, l look, w, _ int) string {
	var items []item
	for _, o := range askOptions {
		items = append(items, item{title: o})
	}
	other := v.other
	items = append(items,
		item{in: &other, ph: "Type your own answer"},
		item{title: "Skip", key: "esc"})
	return l.frame(k, w, panel{
		title: askQuestion,
		body:  l.list(k, items, v.c.pos, 0, len(items), l.inner(w)),
	})
}

// ── Command: accept, edit or dismiss with a reason (picked: Command C) ──

const proposed = "kill 4121"

var commandActions = []item{
	{title: "Accept", key: "a"},
	{title: "Edit", key: "e"},
	{title: "Dismiss", key: "d"},
}

type commandPart struct {
	at      int
	telling bool
	reason  lineInput
}

func newCommandPart() variant { return commandPart{} }

func (v commandPart) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return v, nil, nil
	}
	if v.telling {
		switch key.String() {
		case "enter":
			if v.reason.value == "" {
				return v, nil, done("dismissed")
			}
			return v, nil, done("dismissed, told termwise: " + v.reason.value)
		case "esc":
			return v, nil, done("dismissed")
		default:
			v.reason, _ = v.reason.key(key)
		}
		return v, nil, nil
	}
	n := len(commandActions)
	pick := -1
	switch key.String() {
	case "left", "up":
		v.at = (v.at + n - 1) % n
	case "right", "down":
		v.at = (v.at + 1) % n
	case "a", "y", "1":
		pick = 0
	case "e", "2":
		pick = 1
	case "d", "n", "esc", "3":
		pick = 2
	case "enter":
		pick = v.at
	}
	switch pick {
	case 0:
		return v, nil, done("accepted: put on the shell prompt")
	case 1:
		return v, nil, done("edit command")
	case 2:
		v.telling = true
	}
	return v, nil, nil
}

func (v commandPart) view(k kit, l look, w, _ int) string {
	in := l.inner(w)
	if v.telling {
		return l.frame(k, w, panel{
			title:  "Why not?",
			body:   l.field(k, "", v.reason, "optional", true, in),
			hints:  []string{"enter", "send", "esc", "skip"},
			danger: true,
		})
	}
	body := []string{k.Faint.Render("$ ") + k.Bold.Render(proposed), ""}
	body = append(body, l.actions(k, commandActions, v.at, in)...)
	return l.frame(k, w, panel{
		title: "Put this command on your prompt?",
		body:  body,
	})
}

// ── helpers ──

func nonEmpty(ss ...string) []string {
	var out []string
	for _, s := range ss {
		if strings.TrimSpace(s) != "" && s != " context" {
			out = append(out, s)
		}
	}
	return out
}
