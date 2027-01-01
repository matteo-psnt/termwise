package allowlist

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

func (e *ruleEngine) validateRedirects(redirs []*syntax.Redirect) error {
	for _, redir := range redirs {
		if err := e.validateRedirect(redir); err != nil {
			return err
		}
	}
	return nil
}

func (e *ruleEngine) validateRedirect(redir *syntax.Redirect) error {
	if redir == nil || redir.Word == nil || redir.Hdoc != nil {
		return errors.New("it uses a redirect other than > to /dev/null or a temp file")
	}

	switch redir.Op {
	case syntax.RdrIn:
		fd := ""
		if redir.N != nil {
			fd = redir.N.Value
		}
		if fd != "" && fd != "0" {
			return errors.New("it redirects input into a descriptor other than stdin")
		}
		target, ok := literalWord(redir.Word)
		if !ok {
			return errors.New("it reads input from a path only known when it runs")
		}
		if target != "/dev/null" {
			return fmt.Errorf("it reads input from %s", target)
		}
		return nil

	case syntax.RdrOut, syntax.AppOut:
		fd := ""
		if redir.N != nil {
			fd = redir.N.Value
		}
		if fd != "" && fd != "1" && fd != "2" {
			return errors.New("it redirects a descriptor other than stdout or stderr")
		}
		target, ok := literalWord(redir.Word)
		if !ok {
			return errors.New("it writes output to a path only known when it runs")
		}
		if !e.isSafeRedirectTarget(target) {
			return fmt.Errorf("it writes output to %s, outside the temp directory", target)
		}
		return nil

	case syntax.DplOut:
		srcFD := "1"
		if redir.N != nil {
			srcFD = redir.N.Value
		}
		if srcFD != "1" && srcFD != "2" {
			return errors.New("it duplicates a descriptor other than stdout or stderr")
		}
		target, ok := literalWord(redir.Word)
		if !ok || (target != "1" && target != "2") {
			return errors.New("it duplicates output into a descriptor other than stdout or stderr")
		}
		return nil
	default:
		return errors.New("it uses a redirect other than > to /dev/null or a temp file")
	}
}

// isSafeRedirectTarget reports whether writing to target can only write to
// /dev/null or inside a temp directory, wherever links on the way lead.
func (e *ruleEngine) isSafeRedirectTarget(target string) bool {
	if target == "/dev/null" {
		return true
	}
	// Only a clean path: a ".." after a link goes to the parent of where the
	// link leads, not back along the path as written.
	if !filepath.IsAbs(target) || filepath.Clean(target) != target || strings.ContainsAny(target, "*?[") {
		return false
	}
	resolved, err := resolveExistingPath(target)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(e.redirectRoots, func(root string) bool {
		return resolved == root || strings.HasPrefix(resolved, root+string(filepath.Separator))
	})
}

func defaultRedirectRoots() []string {
	return resolveRoots([]string{"/tmp", "/private/tmp", os.TempDir()})
}

// resolveRoots returns where the directories really are, for comparing with a
// resolved path: on macOS /tmp is a link to /private/tmp. Ones that do not
// exist are left out.
func resolveRoots(dirs []string) []string {
	var roots []string
	for _, dir := range dirs {
		root, err := filepath.EvalSymlinks(dir)
		if err == nil && filepath.IsAbs(root) && !slices.Contains(roots, root) {
			roots = append(roots, root)
		}
	}
	return roots
}

// resolveExistingPath follows every link in target, or in its nearest existing
// parent when target does not exist yet.
func resolveExistingPath(target string) (string, error) {
	for {
		// A dangling link exists itself, and fails to resolve below.
		if _, err := os.Lstat(target); err == nil {
			return filepath.EvalSymlinks(target)
		} else if !os.IsNotExist(err) {
			return "", err
		}
		target = filepath.Dir(target)
	}
}
