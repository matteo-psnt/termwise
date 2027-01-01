package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/matteo-psnt/termwise/internal/cliname"
	"github.com/matteo-psnt/termwise/internal/testenv"
)

func TestOfferInstall(t *testing.T) {
	line := setupLine("zsh") + "\n"
	for _, tt := range []struct {
		name, answer, before string
		shell                string
		loaded               bool
		want                 string
		asks                 bool
	}{
		{name: "enter means yes", answer: "\n", shell: "/bin/zsh", want: line, asks: true},
		{name: "yes", answer: "Y\n", shell: "/bin/zsh", want: line, asks: true},
		{name: "no", answer: "n\n", shell: "/bin/zsh", asks: true},
		{name: "ctrl+d means no", answer: "", shell: "/bin/zsh", asks: true},
		{name: "already in the file", answer: "\n", shell: "/bin/zsh", before: line, want: line},
		{name: "already loaded", answer: "\n", shell: "/bin/zsh", loaded: true},
		{name: "unknown shell", answer: "\n", shell: "/bin/tcsh"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			testenv.Isolate(t)
			t.Setenv("SHELL", tt.shell)
			t.Setenv(cliname.EnvVar, "")
			if tt.loaded {
				t.Setenv(cliname.EnvVar, "tw")
			}
			path := filepath.Join(os.Getenv("HOME"), ".zshrc")
			if tt.before != "" {
				writeTestConfig(t, path, tt.before)
			}

			var out strings.Builder
			if err := offerInstall(strings.NewReader(tt.answer), &out); err != nil {
				t.Fatal(err)
			}
			if got, _ := os.ReadFile(path); string(got) != tt.want {
				t.Errorf("startup file = %q, want %q", got, tt.want)
			}
			if asked := strings.Contains(out.String(), "[Y/n]"); asked != tt.asks {
				t.Errorf("asked = %v, output %q", asked, out.String())
			}
		})
	}
}
