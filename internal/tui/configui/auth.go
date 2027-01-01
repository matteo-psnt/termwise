package configui

import (
	"os"

	"charm.land/bubbles/v2/textinput"

	"github.com/matteo-psnt/termwise/internal/config"
	"github.com/matteo-psnt/termwise/internal/provider"
)

type authMethod struct{ id, label string }

var authMethods = []authMethod{
	{"env", "Environment variable"},
	{"keychain", "System keychain"},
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
			Hint:        "Saved in the system keychain",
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

func authMethodNames() []string {
	out := make([]string, len(authMethods))
	for i, a := range authMethods {
		out[i] = a.label
	}
	return out
}

// newValueInput is the text field for a key, variable, command or URL, sized
// to sit inside a look field.
func newValueInput() textinput.Model {
	ti := textinput.New()
	ti.Prompt = ""
	ti.SetWidth(64)
	return ti
}
