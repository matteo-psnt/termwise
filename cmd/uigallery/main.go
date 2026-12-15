// Command uigallery shows alternative designs for termwise's pickers and
// setup screens, on fixture data, so one can be chosen. It is a development
// tool and is not part of the release.
//
//	go run ./cmd/uigallery
package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/tui/gallery"
)

func main() {
	if _, err := tea.NewProgram(gallery.New()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
