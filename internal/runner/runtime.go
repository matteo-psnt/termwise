package runner

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"charm.land/fantasy"
	"charm.land/lipgloss/v2"

	"github.com/matteo-psnt/termwise/internal/config"
	"github.com/matteo-psnt/termwise/internal/envcontext"
	"github.com/matteo-psnt/termwise/internal/theme"
	"github.com/matteo-psnt/termwise/internal/tty"
	"github.com/matteo-psnt/termwise/internal/tui/look"
)

// runtimeContext is the resolved per-invocation environment shared by every
// non-TUI entry point.
type runtimeContext struct {
	model        fantasy.LanguageModel
	providerName string
	modelID      string
	llmJudge     bool
	providerCfg  config.ProviderConfig
	isTTY        bool
	theme        string // settings.theme, for rendering replies
	env          envcontext.Context
}

// appendPromptStdin appends piped stdin to the prompt. A terminal stdin or an
// empty pipe leaves the prompt untouched.
func appendPromptStdin(prompt string) (string, error) {
	if tty.IsTerminal(os.Stdin) {
		return prompt, nil
	}

	stdin, err := io.ReadAll(os.Stdin)
	if err != nil {
		return "", fmt.Errorf("reading stdin: %w", err)
	}
	if len(stdin) == 0 {
		return prompt, nil
	}
	return prompt + "\n\n" + strings.TrimRight(string(stdin), "\n"), nil
}

// markdownWidth is where tw ask wraps replies, as glamour does by default.
const markdownWidth = 80

func writeRenderedText(text string, isTTY bool, themeName string) {
	if isTTY {
		// Control characters in the model's text would act on the terminal
		// (clear, retitle, write the clipboard) instead of being read.
		text = tty.VisibleControls(text)
		dark := lipgloss.HasDarkBackground(os.Stdin, os.Stdout)
		if gr, err := look.NewMarkdown(dark, theme.Get(themeName), markdownWidth); err == nil {
			if rendered, err := gr.Render(text); err == nil {
				fmt.Print(rendered)
				return
			}
		}
	}
	fmt.Println(text)
}

// finalOutput is what a headless run ends with: a proposed command, or text.
type finalOutput struct {
	Command bool
	Content string
}

// writeFinalOutput prints a final agent response. Commands go out raw so they
// can be piped or pasted; text is rendered as markdown on a terminal.
func writeFinalOutput(output finalOutput, isTTY bool, themeName string) error {
	if output.Command {
		// Piped or captured, the exact command, which a script may run; on a
		// terminal, its control characters shown rather than obeyed.
		if isTTY {
			fmt.Println(tty.VisibleControls(output.Content))
			return nil
		}
		fmt.Println(output.Content)
		return nil
	}
	writeRenderedText(output.Content, isTTY, themeName)
	return nil
}

// resolveRuntime loads config and returns the client, model, output mode, and
// llm_judge setting for this invocation.
func resolveRuntime() (runtimeContext, error) {
	cfgPath, err := config.DefaultConfigPath()
	if err != nil {
		return runtimeContext{}, err
	}
	cfg, rc, err := config.LoadAndResolve(cfgPath)
	if err != nil {
		return runtimeContext{}, err
	}
	model, err := config.NewModelFromResolved(rc)
	if err != nil {
		return runtimeContext{}, err
	}
	return runtimeContext{
		model:        model,
		providerName: rc.ProviderName,
		modelID:      rc.Model,
		llmJudge:     config.ResolveBoolSetting(cfg, "llm_judge"),
		providerCfg:  cfg.Providers[rc.ProviderName],
		isTTY:        tty.IsTerminal(os.Stdout),
		theme:        cfg.Settings.Theme,
		env:          envcontext.Detect(context.Background(), envcontext.Options{ShellHistory: config.ResolveBoolSetting(cfg, "shell_context")}),
	}, nil
}
