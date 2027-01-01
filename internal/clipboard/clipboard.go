// Package clipboard copies text to the clipboard of the machine the user is
// sitting at, which over SSH is not the one termwise runs on.
//
// Two routes lead there. The OS tool (pbcopy, wl-copy, xclip) is reliable but
// only sets this machine's clipboard. The OSC 52 escape sequence reaches the
// user's own terminal through SSH and multiplexers, but not every terminal
// honors it and none reports back. Callers write the sequence themselves, as
// it has to go through whoever owns the terminal, and call Copy for the rest.
package clipboard

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

var (
	errRemote = errors.New("the OS clipboard is not the user's over SSH")
	errNoTool = errors.New("no clipboard tool found")
)

// Copy copies text with the OS clipboard tool. An error means only the
// terminal can have copied it: over SSH the tool is not run, as it would
// overwrite the remote machine's clipboard to no use.
//
// Inside tmux it also hands tmux the text to pass to the terminal, because by
// default tmux drops an OSC 52 sequence written by a program it runs.
func Copy(text string) error {
	if os.Getenv("TMUX") != "" {
		_ = run(text, "tmux", "load-buffer", "-w", "-") // best effort: -w needs tmux 3.2
	}
	if os.Getenv("SSH_CONNECTION") != "" {
		return errRemote
	}
	tool := osTool()
	if tool == nil {
		return errNoTool
	}
	return run(text, tool...)
}

// run runs a command with text on its stdin.
func run(text string, command ...string) error {
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

// osTool returns the command line of the OS clipboard tool, nil if none.
func osTool() []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{"pbcopy"}
	case "windows":
		return []string{"clip"}
	}
	for _, tool := range [][]string{{"wl-copy"}, {"xclip", "-selection", "clipboard"}} {
		if _, err := exec.LookPath(tool[0]); err == nil {
			return tool
		}
	}
	return nil
}
