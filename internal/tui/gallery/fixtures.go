package gallery

import (
	"fmt"
	"strings"

	"github.com/matteo-psnt/termwise/internal/catalog"
)

// fxProvider is a provider as the gallery pretends it is configured.
type fxProvider struct {
	Name    string
	Display string
	// Auth is how the provider gets credentials: "key", "login" or "none".
	Auth   string
	EnvVar string
	// State describes the fake configuration: "env" (key found in the
	// environment), "keychain", "signed-in" or "" (not set up).
	State  string
	Models []catalog.Model
}

func (p fxProvider) configured() bool { return p.State != "" }

// fxCurrent is the model the fake session is using.
var fxCurrent = struct{ Provider, Model, Effort string }{"anthropic", "claude-haiku-5-5", "medium"}

// fxRecent is the fake recently-used list, newest first.
var fxRecent = []string{"anthropic/claude-haiku-5-5", "chatgpt/gpt-6-luna", "anthropic/claude-sonnet-5-5"}

// chatGPTSlugs are the models the test ChatGPT Plus account offered.
var chatGPTSlugs = []string{
	"gpt-6.3-astra", "gpt-6.2-sol", "gpt-6.2-astra", "gpt-6.1-terra", "gpt-6.1-sol",
	"gpt-6-astra", "gpt-6-sol", "gpt-6-luna", "gpt-5.6-luna",
}

func fxProviders() []fxProvider {
	var chat []catalog.Model
	for _, s := range chatGPTSlugs {
		m, ok := catalog.Lookup("chatgpt", s)
		if !ok {
			m = catalog.Model{ID: s, Name: s}
		}
		chat = append(chat, m)
	}
	return []fxProvider{
		{Name: "anthropic", Display: "Anthropic", Auth: "key", EnvVar: "ANTHROPIC_API_KEY", State: "env", Models: catalog.Models("anthropic")},
		{Name: "chatgpt", Display: "ChatGPT plan", Auth: "login", State: "signed-in", Models: chat},
		{Name: "openai", Display: "OpenAI", Auth: "key", EnvVar: "OPENAI_API_KEY", State: "keychain", Models: catalog.Models("openai")},
		{Name: "openrouter", Display: "OpenRouter", Auth: "key", EnvVar: "OPENROUTER_API_KEY", Models: catalog.Models("openrouter")},
		{Name: "groq", Display: "Groq", Auth: "key", EnvVar: "GROQ_API_KEY", Models: catalog.Models("groq")},
		{Name: "deepseek", Display: "DeepSeek", Auth: "key", EnvVar: "DEEPSEEK_API_KEY", Models: catalog.Models("deepseek")},
		{Name: "ollama", Display: "Ollama (local)", Auth: "none"},
	}
}

// fxEntry is one selectable model with its provider.
type fxEntry struct {
	P fxProvider
	M catalog.Model
}

func (e fxEntry) key() string { return e.P.Name + "/" + e.M.ID }

func (e fxEntry) current() bool {
	return e.P.Name == fxCurrent.Provider && e.M.ID == fxCurrent.Model
}

// fxConfiguredModels lists every model of every configured provider.
func fxConfiguredModels() []fxEntry {
	var out []fxEntry
	for _, p := range fxProviders() {
		if !p.configured() {
			continue
		}
		for _, m := range p.Models {
			out = append(out, fxEntry{P: p, M: m})
		}
	}
	return out
}

func fxFind(key string) (fxEntry, bool) {
	for _, e := range fxConfiguredModels() {
		if e.key() == key {
			return e, true
		}
	}
	return fxEntry{}, false
}

// ctxLabel renders a context window as "1M" or "200K".
func ctxLabel(n int) string {
	switch {
	case n <= 0:
		return ""
	case n >= 1_000_000:
		v := float64(n) / 1_000_000
		if v == float64(int(v)) {
			return fmt.Sprintf("%dM", int(v))
		}
		return fmt.Sprintf("%.2gM", v)
	default:
		return fmt.Sprintf("%dK", n/1000)
	}
}

// priceLabel renders "$0.10/$0.50" per million tokens, or "" when unknown.
func priceLabel(p catalog.Pricing) string {
	if p.Input == 0 && p.Output == 0 {
		return ""
	}
	return "$" + trimPrice(p.Input) + "/$" + trimPrice(p.Output)
}

func trimPrice(v float64) string {
	s := fmt.Sprintf("%.2f", v)
	if strings.HasSuffix(s, ".00") {
		return strings.TrimSuffix(s, ".00")
	}
	return s
}

// effortShort is the compact label the status line uses.
func effortShort(e string) string {
	switch e {
	case "medium":
		return "med"
	case "xhigh":
		return "xhigh"
	}
	return e
}

// fuzzy reports whether every word of q appears in s, ignoring case. A
// plain subsequence match over names this long matches almost anything.
func fuzzy(s, q string) bool {
	s = strings.ToLower(s)
	for _, w := range strings.Fields(strings.ToLower(q)) {
		if !strings.Contains(s, w) {
			return false
		}
	}
	return true
}
