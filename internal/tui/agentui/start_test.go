package agentui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGitBranch(t *testing.T) {
	write := func(path, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	write(filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/feat/x\n")
	sub := filepath.Join(repo, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(root, "wt")
	write(filepath.Join(root, "gitdirs", "wt", "HEAD"), "ref: refs/heads/other\n")
	write(filepath.Join(wt, ".git"), "gitdir: ../gitdirs/wt\n")
	detached := filepath.Join(root, "detached")
	write(filepath.Join(detached, ".git", "HEAD"), "0123456789abcdef\n")
	none := filepath.Join(root, "none")
	if err := os.MkdirAll(none, 0o755); err != nil {
		t.Fatal(err)
	}

	for dir, want := range map[string]string{
		repo: "feat/x", sub: "feat/x", wt: "other", detached: "0123456", none: "",
	} {
		if got := gitBranch(dir); got != want {
			t.Errorf("gitBranch(%s) = %q, want %q", dir, got, want)
		}
	}
}
