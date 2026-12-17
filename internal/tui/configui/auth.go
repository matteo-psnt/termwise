package configui

import (
	"os"

	"charm.land/bubbles/v2/textinput"

	"github.com/matteo-psnt/termwise/internal/config"
	"github.com/matteo-psnt/termwise/internal/provider"
	"github.com/matteo-psnt/termwise/internal/tui/look"
)

var authMethods = []struct {
	id    string
	label string
}{
	{"env", "Environment variable"},
	{"keychain", "macOS Keychain"},
	{"cmd", "Shell command"},
}

type authInputConfig struct {
	Label       string
	Hint        string
	Fallback    string
	Placeholder string
	EchoMode    textinput.EchoMode
}

// buildAuthInputConfig returns the label/hint/fallback/placeholder for a given
// provider+method combination. Providers with NoAuth=true take a base URL
// instead of credentials.
func buildAuthInputConfig(providerName, method string) authInputConfig {
	if provider.HasNoAuth(providerName) {
		return authInputConfig{
			Label:       "Base URL",
			Fallback:    defaultOllamaBaseURL,
			Placeholder: defaultOllamaBaseURL,
		}
	}
	switch method {
	case "env":
		def := config.DefaultEnvVar(providerName)
		return authInputConfig{
			Label:       "Environment variable name",
			Fallback:    def,
			Placeholder: def,
		}
	case "cmd":
		return authInputConfig{
			Label:       "Shell command",
			Hint:        "Prints the API key",
			Placeholder: "op read op://vault/item/field",
		}
	case "keychain":
		return authInputConfig{
			Label:       "API key",
			Hint:        "Saved in the macOS Keychain",
			Placeholder: "sk-...",
			EchoMode:    textinput.EchoPassword,
		}
	}
	return authInputConfig{}
}

// envVarDetected reports whether the default env var for provider is set.
func envVarDetected(providerName string) bool {
	defVar := config.DefaultEnvVar(providerName)
	return defVar != "" && os.Getenv(defVar) != ""
}

// authMethodItems lists the auth methods. currentMethod is marked current;
// showDetected notes a default env var that is already set.
func authMethodItems(providerName, currentMethod string, showDetected bool) []look.Item {
	items := make([]look.Item, len(authMethods))
	for i, a := range authMethods {
		items[i] = look.Item{Title: a.label, Current: a.id == currentMethod}
		if showDetected && a.id == "env" && envVarDetected(providerName) {
			items[i].Badge = "✓ " + config.DefaultEnvVar(providerName) + " is set"
		}
	}
	return items
}

// newValueInput is the text field for a key, variable, command or URL, sized
// to sit inside a look field.
func newValueInput() textinput.Model {
	ti := textinput.New()
	ti.CharLimit = 256
	ti.Prompt = ""
	ti.SetWidth(64)
	return ti
}
