package clipboard

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

const command = "printf 'a\\n' |\n  wc -l"

// fakeTools puts stand-ins for tmux and every OS clipboard tool on an
// otherwise empty PATH, outside SSH and tmux. It returns the files that the
// OS tool and tmux write what they were given to.
func fakeTools(t *testing.T) (osCopy, tmuxCopy string) {
	t.Helper()
	dir := t.TempDir()
	osCopy, tmuxCopy = filepath.Join(dir, "os-copy"), filepath.Join(dir, "tmux-copy")
	for name, out := range map[string]string{"pbcopy": osCopy, "wl-copy": osCopy, "xclip": osCopy, "tmux": tmuxCopy} {
		script := "#!/bin/sh\n/bin/cat > '" + out + "'\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	t.Setenv("SSH_CONNECTION", "")
	t.Setenv("TMUX", "")
	return osCopy, tmuxCopy
}

func wantCopied(t *testing.T, file, want string) {
	t.Helper()
	got, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("%s = %q, want %q", filepath.Base(file), got, want)
	}
}

func TestCopyUsesTheOSTool(t *testing.T) {
	osCopy, tmuxCopy := fakeTools(t)
	if err := Copy(command); err != nil {
		t.Fatal(err)
	}
	wantCopied(t, osCopy, command)
	wantCopied(t, tmuxCopy, "")
}

func TestCopyOverSSHLeavesTheRemoteClipboardAlone(t *testing.T) {
	osCopy, tmuxCopy := fakeTools(t)
	t.Setenv("SSH_CONNECTION", "10.0.0.1 5000 10.0.0.2 22")
	t.Setenv("TMUX", "/tmp/tmux-501/default,1,0")
	if err := Copy(command); !errors.Is(err, errRemote) {
		t.Errorf("err = %v, want errRemote", err)
	}
	wantCopied(t, osCopy, "")
	wantCopied(t, tmuxCopy, command)
}

func TestCopyFailsWithoutATool(t *testing.T) {
	fakeTools(t)
	t.Setenv("PATH", t.TempDir())
	if err := Copy(command); err == nil {
		t.Error("a copy with no tool reported success")
	}
}
