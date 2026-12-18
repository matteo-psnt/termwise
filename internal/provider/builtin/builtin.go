// Package builtin registers every built-in provider. Import it once from main
// (and from tests that need the registry populated).
package builtin

import (
	"github.com/matteo-psnt/termwise/internal/provider/anthropic"
	"github.com/matteo-psnt/termwise/internal/provider/chatgpt"
	"github.com/matteo-psnt/termwise/internal/provider/openaicompat"
)

// Registration is explicit rather than left to each package's init(): Go
// initialises packages in an order driven by their dependencies, and the
// display order of providers must not change when a dependency does.
func init() {
	anthropic.Register()
	openaicompat.Register()
	chatgpt.Register()
}
