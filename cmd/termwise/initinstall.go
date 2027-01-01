package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// installInit adds the setup line to the startup file of shell, or of $SHELL
// when shell is empty.
func installInit(out io.Writer, shell string) error {
	shell, path, err := setupTarget(shell)
	if err != nil {
		return err
	}
	added, err := addSetupLine(path, shell)
	if err != nil {
		return err
	}
	if !added {
		_, err = fmt.Fprintf(out, "Already set up in %s\n", path)
		return err
	}
	reload := "exec " + shell
	if shell == "bash" && filepath.Base(path) != ".bashrc" {
		// Only a login bash reads the others.
		reload += " -l"
	}
	_, err = fmt.Fprintf(out, "Added the setup line to %s\nTo start using tw, open a new terminal or run: %s\n", path, reload)
	return err
}

// setupTarget returns the shell to set up, $SHELL when shell is empty, and its
// startup file.
func setupTarget(shell string) (name, path string, err error) {
	if shell == "" {
		login := os.Getenv("SHELL")
		if login == "" {
			return "", "", errors.New("$SHELL is not set — name your shell: zsh, bash, fish")
		}
		shell = filepath.Base(login)
	}
	path, err = startupFile(shell, runtime.GOOS)
	return shell, path, err
}

// startupFile returns the file an interactive shell reads when a terminal
// opens it.
func startupFile(shell, goos string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	switch shell {
	case "zsh":
		return filepath.Join(cmp.Or(os.Getenv("ZDOTDIR"), home), ".zshrc"), nil
	case "fish":
		return filepath.Join(cmp.Or(os.Getenv("XDG_CONFIG_HOME"), filepath.Join(home, ".config")), "fish", "config.fish"), nil
	case "bash":
		if goos != "darwin" {
			return filepath.Join(home, ".bashrc"), nil
		}
		// macOS terminals open login shells, which skip .bashrc and read only
		// the first of these that exists.
		for _, name := range []string{".bash_profile", ".bash_login", ".profile"} {
			path := filepath.Join(home, name)
			if _, err := os.Stat(path); err == nil {
				return path, nil
			}
		}
		return filepath.Join(home, ".bash_profile"), nil
	}
	return "", unsupportedShell(shell)
}

// setupLine does nothing once termwise is uninstalled, so a leftover line does
// not print an error in every new shell.
func setupLine(shell string) string {
	if shell == "fish" {
		return "if command -q termwise; termwise init fish | source; end"
	}
	return fmt.Sprintf(`if command -v termwise >/dev/null; then eval "$(termwise init %s)"; fi`, shell)
}

// hasSetupLine reports whether an uncommented line of a startup file runs the
// setup.
func hasSetupLine(data []byte, shell string) bool {
	return regexp.MustCompile(`(?m)^[^#\n]*\btermwise[ \t]+init[ \t]+` + shell + `\b`).Match(data)
}

// addSetupLine appends the setup line to path unless it is there, and reports
// whether it did. Appending in place keeps the file's permissions and follows
// a symlink into a dotfiles repo.
func addSetupLine(path, shell string) (added bool, err error) {
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if hasSetupLine(data, shell) {
		return false, nil
	}

	line := setupLine(shell) + "\n"
	if len(data) > 0 && !strings.HasSuffix(string(data), "\n") {
		line = "\n" + line
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return false, err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return false, err
	}
	_, err = f.WriteString(line)
	return true, errors.Join(err, f.Close())
}
