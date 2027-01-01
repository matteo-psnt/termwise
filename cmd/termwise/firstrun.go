package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/matteo-psnt/termwise/internal/cliname"
	"github.com/matteo-psnt/termwise/internal/config"
	"github.com/matteo-psnt/termwise/internal/keybinding"
)

// firstRun sets termwise up and returns the runtime, so the prompt someone
// started with is answered rather than met with instructions.
func firstRun() (tuiRuntime, error) {
	cfgPath, err := config.DefaultConfigPath()
	if err != nil {
		return tuiRuntime{}, err
	}
	if err := openConfig(context.Background(), cfgPath, config.FileConfig{}, false); err != nil {
		return tuiRuntime{}, err
	}
	rt, err := resolveTUIRuntime()
	if err != nil {
		return tuiRuntime{}, err
	}
	return rt, offerInstall(os.Stdin, os.Stdout)
}

// offerInstall asks to add the setup line to the shell's startup file, unless
// it is there already or the shell is not one we know.
func offerInstall(in io.Reader, out io.Writer) error {
	if os.Getenv(cliname.EnvVar) != "" {
		return nil // started by the integration itself
	}
	shell, path, err := setupTarget("")
	if err != nil {
		return nil //nolint:nilerr // Nothing to offer: termwise works without it.
	}
	if data, _ := os.ReadFile(path); hasSetupLine(data, shell) {
		return nil
	}

	_, _ = fmt.Fprintf(out, "Add the tw command and the %s shortcut to %s? [Y/n] ", keybinding.Label(readKeybinding()), path)
	answer, err := bufio.NewReader(in).ReadString('\n')
	if err != nil { // Ctrl+D is not the Enter that means yes
		_, _ = fmt.Fprintln(out)
		answer = "no"
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "", "y", "yes":
		return installInit(out, shell)
	}
	return nil
}
