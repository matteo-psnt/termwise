package agentui

import (
	"os"
	"path/filepath"
	"strings"
)

// workDirFull returns the absolute working directory, or "." when it cannot be
// determined — ReadDir(".") then still lists something sensible.
func workDirFull() string {
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return wd
}

// workDirShort is the working directory with the home directory as ~.
func workDirShort() string {
	wd := workDirFull()
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if wd == home {
			return "~"
		}
		if rest, ok := strings.CutPrefix(wd, home+string(filepath.Separator)); ok {
			return "~" + string(filepath.Separator) + rest
		}
	}
	return wd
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
