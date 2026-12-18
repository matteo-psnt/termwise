// Command uigallery shows proposed designs for termwise's start screen,
// working state and conversation, side by side with today's. Throwaway: it
// runs on fixture data, reads no keys and calls no provider.
package main

import (
	"fmt"
	"os"

	"github.com/matteo-psnt/termwise/internal/tui/gallery"
)

func main() {
	if err := gallery.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
