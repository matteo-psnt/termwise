package allowlist

import (
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Each of these runs something other than what its words say, by way of the
// shell or of the command that gets them, and used to run unasked.
func TestDisguisedWritesNeedApproval(t *testing.T) {
	t.Parallel()
	for _, command := range []string{
		// The shell drops a backslash and expands braces.
		`find . \-delete`,
		`find . -\delete`,
		`find . -del\ete`,
		"find . -del\\\nete",
		"find . \"-del\\\nete\"",
		`sort \-o out in`,
		`git diff \--output=x`,
		`s\ort -o out in`,
		`find . {-delete,-print}`,
		`find . -{delete,print}`,
		`find . {"-delete",-print}`,
		`sort {-o,out} in`,
		`sort -{o,u} out in`,
		`sort -{n..p} in`,
		`uniq {in,out}`,
		// A file in the current directory can be named like a flag, or there
		// can be more of them than the command has operands to read.
		`rg x *`,
		`rg x [-]*`,
		`sort ?*`,
		`sort -*`,
		`uniq in*`,
		`xxd in*`,
		`find * -name x`,
		`git -C a* status`,
		`cat x | xargs grep y *`,
		// find ends -exec only at ";", or at "+" straight after "{}".
		`find . -exec sort '\;' -o out \;`,
		`find . -exec sort + -o out \;`,
		// The parser and bash read these differently.
		"echo \"$\\\n(rm x)\"",
		"echo a # \\\nrm x",
		"ls \\\r\nrm x",
		"find . -name x $ê-delete",
		"find . -name x \"$ê-delete\"",
		"uniq x \r",
		"uniq x \f",
		"uniq x \u00a0",
		// What find puts in place of {} is not known here.
		`find . -exec uniq {} +`,
		`find . -exec xxd {} +`,
		`find -f -oout -exec sort {} \;`,
		// These xargs flags take no separate value, so rm is the command.
		`echo x | xargs -l rm cat`,
		`echo x | xargs --eof rm cat`,
		`echo x | xargs --max-lines rm cat`,
		`echo ./x | xargs -I cat cat`,
		`echo ./x | xargs -Icat cat`,
		`echo ./x | xargs -tIcat cat`,
		`echo ./x | xargs -0Icat cat`,
		`echo ./x | xargs --replace=at cat`,
		// A variable set here changes what the next command is.
		`printf -v PATH . && ls`,
		`printf -vPATH . && ls`,
		`printf *`,
	} {
		if !NeedsApproval(command) {
			t.Errorf("NeedsApproval(%q) = false", command)
		}
	}
}

// Flags of allowed tools that write files or run programs, found in review.
func TestToolFlagsThatDoMoreNeedApproval(t *testing.T) {
	t.Parallel()
	for _, command := range []string{
		`less x`, `more x`, `pnpm list`, `cargo metadata`, `poetry show`, `ruff check --no-fix .`, `git help -w log`,
		`git --git-dir=x status`, `git --git-dir x status`,
		`go vet -fix ./...`, `go list -debug-trace=k .`, `go list -export -gcflags=-cpuprofile=/x .`,
		`go list -mod=mod ./...`, `go list -mod mod ./...`, `go vet --vettool=x .`,
		`kubectl get pods --kuberc=x`, `kubectl version --profile=cpu --profile-output=x`, `kubectl cluster-info dump --output-directory=x`,
		`gem list --config-file=x`, `npm view x --git=/x`, `npm view git+file:///x/y`, `npm view a/b`, `npm ls --logs-dir=x`,
		`docker-compose config -o x`, `docker-compose config --output x`, `pip3 list --log x`, `sysctl -f x`,
		`brew info --github x`, `brew search --debian x`, `apt list -o Dir::Bin::dpkg=./x`, `rpm -q --specfile x.spec`,
	} {
		if !NeedsApproval(command) {
			t.Errorf("NeedsApproval(%q) = false", command)
		}
	}
}

// The strictness above must not cost a prompt for what is exactly as written.
func TestPlainWordsStayApproved(t *testing.T) {
	t.Parallel()
	for _, command := range []string{
		`ls *.go`,
		`grep -n foo *.go`,
		`cat src/*.txt | wc -l`,
		`grep "foo\.bar" x`,
		`grep "\$HOME \"x\"" x`,
		`rg '\bfoo\b' .`,
		`rg 'a{1,3}' .`,
		`find . -name '*.go'`,
		`find . \( -name a -o -name b \) -print`,
		`find . \! -name a`,
		`find . -type f -exec grep -l foo {} \;`,
		`find . -type f -exec grep -l foo {} +`,
		`find . -type f -exec wc -l {} ';'`,
		`git show HEAD@{1}`,
		`grep "foo$" x`,
		"ls\t-la\n",
		`npm view @types/node version`,
		`go list -m -json all`,
		`go list -mod=readonly -f '{{.Dir}}' ./...`,
		`go vet ./...`,
		`go doc -src fmt.Println`,
		`printf '%s\n' x`,
		`git diff HEAD~1 -- cmd`,
		`echo x | xargs -l cat`,
		`echo x | xargs -l2 cat`,
		`echo x | xargs --max-lines=2 cat`,
	} {
		if reason := ApprovalReason(command); reason != "" {
			t.Errorf("ApprovalReason(%q) = %q", command, reason)
		}
	}
}

// The rules judge the words literalWord returns, so they must be the words
// bash passes on. This compares the two over many random words. The alphabet
// has nothing that could run a command, and globbing is off, as globs are
// judged separately.
func TestLiteralWordsAreWhatBashPasses(t *testing.T) {
	t.Parallel()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("needs bash")
	}
	alphabet := []rune("-o{},.\\\"'a1;()!* \n\tàê\u00a0$")
	rng := rand.New(rand.NewPCG(1, 2))
	e := engine()
	// Each command prints its words and then a lone newline, all NUL-ended.
	var script strings.Builder
	script.WriteString("set -f\np() { for w; do printf '%s\\0' \"$w\"; done; printf '\\n\\0'; }\n")
	var commands []string
	var want [][]string
	for len(commands) < 5000 {
		word := make([]rune, 1+rng.IntN(9))
		for i := range word {
			word[i] = alphabet[rng.IntN(len(alphabet))]
		}
		command := "echo " + string(word)
		segments, err := e.parseCommand(command)
		if err != nil || misreadable(command) {
			continue
		}
		commands = append(commands, command)
		want = append(want, segments[0].Args)
		script.WriteString("p " + string(word) + "\n")
	}

	cmd := exec.Command(bash, "--norc", "-c", script.String())
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	words := strings.Split(string(out), "\x00")
	for i, command := range commands {
		end := slices.Index(words, "\n")
		if end < 0 {
			t.Fatalf("bash ran %d commands, want %d", i, len(commands))
		}
		if got := words[:end]; !slices.Equal(got, want[i]) {
			t.Errorf("%q: bash passes %q, the rules saw %q", command, got, want[i])
		}
		words = words[end+1:]
	}
}

func TestRedirectsCannotLeaveTempThroughALink(t *testing.T) {
	t.Parallel()
	temp, outside := t.TempDir(), t.TempDir()
	// t.TempDir is itself under the temp directory, so give the engine only
	// one of the two as its root.
	e := newRuleEngine(loadBuiltinRules())
	e.redirectRoots = resolveRoots([]string{temp})
	if err := os.WriteFile(filepath.Join(outside, "existing"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(outside, "dir"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "dir"), filepath.Join(temp, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(temp, "up")); err != nil {
		t.Fatal(err)
	}
	for target, want := range map[string]bool{
		temp + "/new":            false,
		temp + "/up/existing":    true,
		temp + "/up/new":         true,
		temp + "/up/dir/new":     true,
		temp + "/link/../escape": true,
		temp + "/../escape":      true,
		outside + "/existing":    true,
	} {
		if got := e.needsApproval("echo x > '" + target + "'"); got != want {
			t.Errorf("needsApproval(> %s) = %v, want %v", target, got, want)
		}
	}
}
