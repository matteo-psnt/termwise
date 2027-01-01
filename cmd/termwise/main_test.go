package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/matteo-psnt/termwise/internal/testenv"
)

// Plain English after `tw` has to reach the agent word for word, while our own
// flags and commands keep working. Every case also runs the way the shell
// wrapper calls it, with --session-id in front.
func TestCommandLineParsing(t *testing.T) {
	testenv.Isolate(t)

	type call struct {
		name   string
		resume bool
		args   []string
	}
	var got *call
	var sessionID string
	record := func(name string) func(*cobra.Command, []string) error {
		return func(cmd *cobra.Command, args []string) error {
			resume, _ := cmd.Flags().GetBool("resume")
			sessionID, _ = cmd.Flags().GetString("session-id")
			got = &call{name, resume, args}
			return nil
		}
	}
	root := newRootCmd()
	root.RunE = record("root")
	for _, c := range []*cobra.Command{askCmd, explainCmd} {
		run := c.RunE
		c.RunE = record(c.Name())
		t.Cleanup(func() { c.RunE = run })
	}

	for _, tt := range []struct {
		line string
		want *call  // nil when nothing may reach the agent
		out  string // expected in the output, for those
	}{
		{"", &call{"root", false, nil}, ""},
		{"what does tar -xzf do", &call{"root", false, strings.Fields("what does tar -xzf do")}, ""},
		{"--resume and then --help", &call{"root", true, strings.Fields("and then --help")}, ""},
		{"ask what does rsync -a do", &call{"ask", false, strings.Fields("what does rsync -a do")}, ""},
		{"explain", &call{"explain", false, nil}, ""},
		{"explain tar -xzf a.tgz", &call{"explain", false, strings.Fields("tar -xzf a.tgz")}, ""},
		{"explain ls --help", &call{"explain", false, strings.Fields("ls --help")}, ""},
		{"explain git checkout -- a", &call{"explain", false, strings.Fields("git checkout -- a")}, ""},
		{"explain --resume ls -a", &call{"explain", true, strings.Fields("ls -a")}, ""},
		{"--resume explain ls -a", &call{"explain", true, strings.Fields("ls -a")}, ""},
		{"help me find files --size big", &call{"root", false, strings.Fields("help me find files --size big")}, ""},
		{"init a repo with --bare", &call{"root", false, strings.Fields("init a repo with --bare")}, ""},
		{"init zsh plugins for me", &call{"root", false, strings.Fields("init zsh plugins for me")}, ""},
		{"init a project and --install", &call{"root", false, strings.Fields("init a project and --install")}, ""},

		{"--help", nil, "Available Commands:"},
		{"--version", nil, "version"},
		{"help", nil, "Available Commands:"},
		{"help config", nil, "Manage termwise configuration"},
		{"help completion", nil, "autocompletion"},
		{"explain --help", nil, "flag by flag"},
		{"config typo", nil, "Manage termwise configuration"},
		{"config model set --help", nil, "Set the model"},
		{"init", nil, "accepts 1 arg(s), received 0"},
		{"init zsh", nil, ""},
		{"init zhs", nil, "unsupported shell"},
		{"init zsh --install", nil, ".zshrc"},
		{"init --install zsh", nil, ".zshrc"},
		{"init --install", nil, "$SHELL is not set"},
		{"init zhs --install", nil, "supported: zsh, bash, fish"},
		{"init --install a project", nil, "accepts at most 1 arg(s)"},
	} {
		for _, prefix := range []string{"", "--session-id 7 "} {
			line := prefix + tt.line
			got, sessionID = nil, ""
			var out bytes.Buffer
			root.SetOut(&out)
			root.SetErr(&out)
			root.SetArgs(strings.Fields(line))
			cmd, err := root.ExecuteC()
			if err != nil {
				out.WriteString(err.Error())
			}
			// The commands are globals, so a parsed flag would leak into the
			// next case.
			cmd.Flags().VisitAll(func(f *pflag.Flag) {
				_ = f.Value.Set(f.DefValue)
				f.Changed = false
			})

			if tt.want == nil {
				if got != nil || !strings.Contains(out.String(), tt.out) {
					t.Errorf("tw %s: agent got %+v, output %q; want output containing %q", line, got, out.String(), tt.out)
				}
				continue
			}
			if got == nil {
				t.Errorf("tw %s: never reached the agent: %s", line, out.String())
				continue
			}
			if got.name != tt.want.name || got.resume != tt.want.resume || !slices.Equal(got.args, tt.want.args) {
				t.Errorf("tw %s: got %+v, want %+v", line, *got, *tt.want)
			}
			if prefix != "" && sessionID != "7" {
				t.Errorf("tw %s: session id = %q, want 7", line, sessionID)
			}
		}
	}
}
