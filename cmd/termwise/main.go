package main

import (
	"charm.land/fantasy"

	"errors"
	"fmt"
	"os"
	"regexp"
	"runtime/debug"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/spf13/cobra"

	"github.com/matteo-psnt/termwise/internal/catalog"
	"github.com/matteo-psnt/termwise/internal/cliname"
	"github.com/matteo-psnt/termwise/internal/clipboard"
	"github.com/matteo-psnt/termwise/internal/config"
	_ "github.com/matteo-psnt/termwise/internal/provider/builtin"
	"github.com/matteo-psnt/termwise/internal/tty"
	"github.com/matteo-psnt/termwise/internal/tui/agentui"
)

// Injected at build time by goreleaser's ldflags. The defaults are what a
// `go install` or a local `go build` reports, which is all either can honestly
// say about where the binary came from.
var (
	version = "dev"
	commit  = "none"
)

// versionString renders what `tw --version` prints. The commit is what makes a
// bug report from a dev build actionable, so it is included whenever there is
// one to show.
func versionString() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		info = nil
	}
	v, c := buildVersion(version, commit, info)
	if c == "none" {
		return v
	}
	return fmt.Sprintf("%s (%s)", v, c)
}

// buildVersion fills in what ldflags left at its default from the Go build
// info: `go install …@latest` stamps the module version, and a build from a
// checkout stamps the VCS revision. Values set by goreleaser always win.
// pseudoVersion matches a Go pseudo-version such as
// v0.1.2-0.20261022043432-ebe03eab4f9c, with any +build suffix.
var pseudoVersion = regexp.MustCompile(`[-.](0\.)?\d{14}-[0-9a-f]{12}(\+[0-9A-Za-z.-]+)?$`)

func buildVersion(version, commit string, info *debug.BuildInfo) (string, string) {
	if info == nil {
		return version, commit
	}
	if version == "dev" && info.Main.Version != "" && info.Main.Version != "(devel)" {
		version = info.Main.Version
		// A source build is stamped with a pseudo-version, which already
		// ends in the revision, or a tag with +dirty: a "(rev)" suffix
		// would only repeat what the version says.
		if pseudoVersion.MatchString(version) || strings.HasSuffix(version, "+dirty") {
			return version, commit
		}
	}
	if commit == "none" {
		var rev string
		var modified bool
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				rev = s.Value
			case "vcs.modified":
				modified = s.Value == "true"
			}
		}
		if rev != "" {
			if len(rev) > 12 {
				rev = rev[:12]
			}
			if modified {
				rev += "-dirty"
			}
			commit = rev
		}
	}
	return version, commit
}

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   cliname.Name() + " [prompt]",
		Short: "Terminal AI assistant",
		Long: fmt.Sprintf("%[1]s — open the agent TUI, optionally with an initial prompt. "+
			"Use `%[1]s ask` for a headless agent response.", cliname.Name()),
		// Cobra turns this into --version for free.
		Version: versionString(),
		Args:    cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			sessionID, _ := cmd.Flags().GetString("session-id")
			resume, _ := cmd.Flags().GetBool("resume")
			shellWidget, _ := cmd.Flags().GetBool("shell-widget")
			if shellWidget {
				return runShellWidget(sessionID, resume, args)
			}

			return openTUI(strings.Join(args, " "), sessionID, resume)
		},
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	// session-id is persistent so the shell wrapper can put it before any
	// subcommand, and resume so it works on either side of explain.
	// shell-widget stays root-local — it has no meaning anywhere else.
	root.PersistentFlags().String("session-id", "", "")
	root.PersistentFlags().Lookup("session-id").Hidden = true
	root.PersistentFlags().Bool("resume", false, "Resume this terminal's last session, or the latest from any terminal if it has none")
	root.Flags().Bool("shell-widget", false, "")
	root.Flags().Lookup("shell-widget").Hidden = true

	root.AddCommand(askCmd)
	root.AddCommand(explainCmd)
	root.AddCommand(initCmd)
	root.AddCommand(configCmd)
	root.AddCommand(loginCmd)
	root.AddCommand(logoutCmd)

	// `tw help me find big files` is a prompt: help is only the help command on
	// its own or before one of our commands.
	root.InitDefaultHelpCmd()
	help, _, _ := root.Find([]string{"help"})
	showHelp := help.Run
	help.RunE = func(cmd *cobra.Command, args []string) error {
		if topic, _, _ := root.Find(args); topic == root && len(args) > 0 {
			return root.RunE(cmd, append([]string{"help"}, args...))
		}
		showHelp(cmd, args)
		return nil
	}

	// Everything after the first prompt word is prompt text, so a command in it
	// keeps its own flags: `tw what does tar -xzf do`.
	for _, c := range []*cobra.Command{root, askCmd, explainCmd, initCmd, help} {
		c.Flags().SetInterspersed(false)
	}

	return root
}

func main() {
	// Model metadata refreshes from catwalk in the background when the cache is
	// over a day old; nothing waits on it.
	catalog.RefreshInBackground()

	if err := newRootCmd().Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %s\n", cliname.Name(), err)
		os.Exit(1)
	}
}

func openTUI(initialPrompt string, sessionID string, forceResume bool) error {
	rt, err := resolveTUIRuntime()
	if errors.Is(err, config.ErrNoConfig) && interactive() {
		rt, err = firstRun()
	}
	if err != nil {
		return err
	}
	command, err := agentui.Open(rt.providerName, rt.model, rt.modelID, rt.cfgPath, initialPrompt, sessionID, forceResume)
	if err != nil {
		return err
	}
	if command != "" {
		copyCommand(command)
	}
	return nil
}

// copyCommand copies an accepted command and prints it, so it is not lost if
// the copy never arrives: a terminal does not say whether it honored one.
func copyCommand(command string) {
	note := "Copied to clipboard"
	if err := clipboard.Copy(command); err != nil {
		note = "Sent to your terminal's clipboard"
	}
	fmt.Println(tty.VisibleControls(command))
	fmt.Fprintln(os.Stderr, ansi.SetSystemClipboard(command)+note)
}

type tuiRuntime struct {
	cfgPath      string
	providerName string
	model        fantasy.LanguageModel
	modelID      string
}

func resolveTUIRuntime() (tuiRuntime, error) {
	cfgPath, err := config.DefaultConfigPath()
	if err != nil {
		return tuiRuntime{}, err
	}
	// TUI surfaces config warnings inline (the alt-screen wipes stderr).
	// Non-TUI commands (ask, config) still emit them to stderr.
	rc, err := config.LoadRuntimeConfig(cfgPath)
	if err != nil {
		return tuiRuntime{}, err
	}
	model, err := config.NewModelFromResolved(rc)
	if err != nil {
		return tuiRuntime{}, err
	}
	return tuiRuntime{
		cfgPath:      cfgPath,
		providerName: rc.ProviderName,
		model:        model,
		modelID:      rc.Model,
	}, nil
}

// emitConfigWarnings prints any non-fatal config warnings to stderr. Safe to
// call before the TUI takes over; warnings land in the user's terminal
// scrollback (or stderr for non-interactive commands).
func emitConfigWarnings(cfgPath string) {
	for _, w := range config.CheckConfigWarnings(cfgPath) {
		fmt.Fprintf(os.Stderr, "%s: warning: %s\n", cliname.Name(), w)
	}
}

func runShellWidget(sessionID string, forceResume bool, args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("shell widget mode does not accept positional arguments")
	}
	rt, err := resolveTUIRuntime()
	if err != nil {
		return err
	}
	result, err := agentui.OpenShellWidget(rt.providerName, rt.model, rt.modelID, rt.cfgPath, sessionID, forceResume)
	if err != nil {
		return err
	}
	fmt.Print(result)
	return nil
}
