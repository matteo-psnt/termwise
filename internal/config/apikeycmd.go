package config

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// apiKeyCmdTimeout bounds api_key_cmd. It is long enough for a biometric or
// master-password unlock prompt. A var so tests can shorten it.
var apiKeyCmdTimeout = 30 * time.Second

// runAPIKeyCmd runs an api_key_cmd and returns the key it printed.
func runAPIKeyCmd(command string) (string, error) {
	// A password manager waiting to be unlocked, or for input it will never
	// get, would otherwise hang every entry point. Stdin is left unset, so
	// the command reads /dev/null rather than the terminal.
	ctx, cancel := context.WithTimeout(context.Background(), apiKeyCmdTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	// Killing sh does not kill what it started, which can hold the output
	// pipe open; stop waiting for it shortly after.
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if ctx.Err() == context.DeadlineExceeded {
		return "", fmt.Errorf("api_key_cmd timed out after %s", apiKeyCmdTimeout)
	}
	// A background child the command started (`echo key; sleep 3 &`) can
	// hold stdout open after the command itself has exited 0. That trips
	// WaitDelay, but the key it printed is complete.
	if errors.Is(err, exec.ErrWaitDelay) && cmd.ProcessState != nil &&
		cmd.ProcessState.ExitCode() == 0 && len(bytes.TrimSpace(out)) > 0 {
		err = nil
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && len(exitErr.Stderr) > 0 {
			return "", fmt.Errorf("api_key_cmd failed: %s", firstLine(string(exitErr.Stderr), 200))
		}
		return "", fmt.Errorf("api_key_cmd failed: %w", err)
	}
	key := strings.TrimSpace(string(out))
	if key == "" {
		return "", errors.New("api_key_cmd produced no output")
	}
	return key, nil
}

// firstLine returns the first non-blank line of s, cut to at most n runes.
// A password manager's stderr can run long or echo more than an error
// message, and the result ends up in terminal output and bug reports.
func firstLine(s string, n int) string {
	for line := range strings.Lines(s) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if r := []rune(line); len(r) > n {
			return string(r[:n]) + "…"
		}
		return line
	}
	return ""
}
