package gallery

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// setupFlow is the provider setup sequence every setup variant shares:
// provider → method → value or browser → verifying → done. Variants differ in
// how they draw it and in the methods they offer. Nothing is saved; a key
// containing "bad" fails verification so the error state can be seen.
type setupFlow struct {
	step    setupStep
	provs   []fxProvider
	pc      cursor
	prov    fxProvider
	methods []method
	mc      cursor
	method  method
	in      lineInput
	err     string
	frame   int
	// methodsFor lists the ways a provider can connect, in display order.
	methodsFor func(fxProvider) []method
}

type setupStep int

const (
	stepProvider setupStep = iota
	stepMethod
	stepValue
	stepBrowser
	stepVerify
	stepDone
)

// method is one way to connect a provider.
type method struct {
	id    string // login, keychain, env, cmd, url
	title string
	desc  string
}

type verifiedMsg struct{ ok bool }
type spinMsg struct{}

var spinFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func (f setupFlow) spinner() string { return spinFrames[f.frame%len(spinFrames)] }

func spinTick() tea.Cmd {
	return tea.Tick(90*time.Millisecond, func(time.Time) tea.Msg { return spinMsg{} })
}

// defaultMethods is termwise's set: sign in where the provider supports it,
// otherwise the three places a key can live.
func defaultMethods(p fxProvider) []method {
	switch p.Auth {
	case "login":
		return []method{{id: "login", title: "Sign in with ChatGPT", desc: "Uses your Plus or Pro plan's usage, no API key"}}
	case "none":
		return []method{{id: "url", title: "Server URL", desc: "Where Ollama is listening"}}
	}
	return []method{
		{id: "keychain", title: "Paste a key", desc: "Saved in the macOS Keychain"},
		{id: "env", title: "Read an environment variable", desc: "Uses $" + p.EnvVar + " from your shell"},
		{id: "cmd", title: "Run a command", desc: "Prints the key, e.g. op read op://…"},
	}
}

func newSetupFlow(methodsFor func(fxProvider) []method) setupFlow {
	f := setupFlow{provs: fxProviders(), methodsFor: methodsFor}
	f.pc = cursor{n: len(f.provs), height: 10}
	return f
}

// pickProvider moves to the method step, or straight on when there is one
// method.
func (f setupFlow) pickProvider(p fxProvider) (setupFlow, tea.Cmd) {
	f.prov = p
	f.methods = f.methodsFor(p)
	f.mc = cursor{n: len(f.methods)}
	if len(f.methods) == 1 {
		return f.pickMethod(f.methods[0])
	}
	f.step = stepMethod
	return f, nil
}

func (f setupFlow) pickMethod(m method) (setupFlow, tea.Cmd) {
	f.method = m
	f.err = ""
	f.in = lineInput{mask: m.id == "keychain"}
	switch m.id {
	case "login":
		f.step = stepBrowser
	case "env":
		f.in.value = f.prov.EnvVar
		f.step = stepValue
	case "url":
		f.in.value = "http://localhost:11434/v1"
		f.step = stepValue
	default:
		f.step = stepValue
	}
	return f, nil
}

// submit starts the fake verification.
func (f setupFlow) submit() (setupFlow, tea.Cmd) {
	if f.step == stepValue && strings.TrimSpace(f.in.value) == "" {
		f.err = "API key cannot be empty"
		return f, nil
	}
	ok := !strings.Contains(strings.ToLower(f.in.value), "bad")
	f.step = stepVerify
	f.err = ""
	return f, tea.Batch(spinTick(), tea.Tick(1400*time.Millisecond, func(time.Time) tea.Msg { return verifiedMsg{ok: ok} }))
}

// back goes one step back and reports false when there is nowhere to go.
func (f setupFlow) back() (setupFlow, bool) {
	switch f.step {
	case stepMethod:
		f.step = stepProvider
	case stepValue, stepBrowser:
		if len(f.methods) > 1 {
			f.step = stepMethod
		} else {
			f.step = stepProvider
		}
		f.err = ""
	case stepProvider:
		return f, false
	}
	return f, true
}

// tick handles the non-key messages: spinner frames and the fake result.
func (f setupFlow) tick(msg tea.Msg) (setupFlow, tea.Cmd) {
	switch msg := msg.(type) {
	case spinMsg:
		if f.step == stepVerify {
			f.frame++
			return f, spinTick()
		}
	case verifiedMsg:
		if f.step != stepVerify {
			return f, nil
		}
		if msg.ok {
			f.step = stepDone
		} else {
			f.err = "The provider rejected this key (401)."
			if f.method.id == "login" {
				f.step = stepBrowser
			} else {
				f.step = stepValue
			}
		}
	}
	return f, nil
}

// stateLine says how the fake provider is set up, in Pi's words.
func stateLine(p fxProvider) string {
	switch p.State {
	case "env":
		return "✓ env: " + p.EnvVar
	case "keychain":
		return "✓ keychain"
	case "signed-in":
		return "✓ signed in"
	}
	if p.Auth == "none" {
		return "• not set up · local"
	}
	return "• not configured"
}

// fakeURL is the shape of the sign-in link, not a working one.
const fakeURL = "https://auth.openai.com/api/accounts/authorize?client_id=…&redirect_uri=http%3A%2F%2F127.0.0.1%3A53682%2Fauth%2Fcallback"

// handle runs the keys every setup variant shares. Variants handle their own
// keys first and fall back to this.
func (f setupFlow) handle(msg tea.Msg) (setupFlow, tea.Cmd, *outcome) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		f, cmd := f.tick(msg)
		return f, cmd, nil
	}
	if f.step == stepDone {
		return f, nil, done("connected " + f.prov.Display + " (nothing was saved)")
	}
	if key.String() == "esc" {
		if f.step == stepVerify {
			return f, nil, nil
		}
		nf, ok := f.back()
		if !ok {
			return f, nil, done("cancelled")
		}
		return nf, nil, nil
	}
	switch f.step {
	case stepProvider:
		if c, moved := navKey(f.pc, key, true); moved {
			f.pc = c
		} else if key.String() == "enter" {
			nf, cmd := f.pickProvider(f.provs[f.pc.pos])
			return nf, cmd, nil
		}
	case stepMethod:
		if c, moved := navKey(f.mc, key, true); moved {
			f.mc = c
		} else if key.String() == "enter" {
			nf, cmd := f.pickMethod(f.methods[f.mc.pos])
			return nf, cmd, nil
		}
	case stepValue:
		if key.String() == "enter" {
			nf, cmd := f.submit()
			return nf, cmd, nil
		}
		if in, changed := f.in.key(key); changed {
			f.in = in
			f.err = ""
		}
	case stepBrowser:
		switch key.String() {
		case "enter":
			nf, cmd := f.submit()
			return nf, cmd, nil
		case "c":
			f.err = ""
			return f, nil, nil
		}
	}
	return f, nil, nil
}
