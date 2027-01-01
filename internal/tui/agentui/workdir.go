package agentui

import (
	"os"
	"path/filepath"
	"strings"
)

// workDir is the working directory, looked up once at startup: the @-dropdown
// lists relative to it on every keystroke.
type workDir struct {
	full   string
	short  string // home as ~
	branch string // the git branch checked out there, for the start screen
}

// currentWorkDir falls back to "." when the directory cannot be determined:
// ReadDir(".") then still lists something sensible.
func currentWorkDir() workDir {
	wd, err := os.Getwd()
	if err != nil {
		wd = "."
	}
	return workDir{full: wd, short: shortenHome(wd), branch: gitBranch(wd)}
}

// shortenHome writes the home directory at the start of path as ~.
func shortenHome(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	if path == home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok {
		return "~" + string(filepath.Separator) + rest
	}
	return path
}

// gitBranch names the branch checked out in dir or the nearest folder above
// it with a .git, or the short commit when detached. It reads .git/HEAD
// rather than running git, to keep startup quick, and is empty outside a
// repository.
func gitBranch(dir string) string {
	for {
		dotGit := filepath.Join(dir, ".git")
		if fi, err := os.Stat(dotGit); err == nil {
			gitDir := dotGit
			if !fi.IsDir() {
				// A worktree or submodule: .git names the real git dir.
				data, err := os.ReadFile(dotGit)
				if err != nil {
					return ""
				}
				p, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir: ")
				if !ok {
					return ""
				}
				if !filepath.IsAbs(p) {
					p = filepath.Join(dir, p)
				}
				gitDir = p
			}
			head, err := os.ReadFile(filepath.Join(gitDir, "HEAD"))
			if err != nil {
				return ""
			}
			h := strings.TrimSpace(string(head))
			if ref, ok := strings.CutPrefix(h, "ref: refs/heads/"); ok {
				return ref
			}
			return h[:min(len(h), 7)]
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}
