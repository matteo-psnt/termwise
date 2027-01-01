package main

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/matteo-psnt/termwise/internal/config"
	"github.com/matteo-psnt/termwise/internal/keybinding"
)

var initCmd = &cobra.Command{
	Use:   "init [zsh|bash|fish]",
	Short: "Output shell integration setup code",
	Long: `Output shell integration setup for your shell's startup file.

  termwise init --install    add it to that file, for the shell in $SHELL

Or add the line yourself:
  eval "$(termwise init zsh)"     # ~/.zshrc
  eval "$(termwise init bash)"    # ~/.bashrc, or ~/.bash_profile on macOS
  termwise init fish | source     # ~/.config/fish/config.fish`,
	Args:          cobra.ArbitraryArgs,
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		install, _ := cmd.Flags().GetBool("install")
		// Flag parsing stops at the first word, so that prompts keep theirs.
		if len(args) == 2 && args[1] == "--install" {
			install, args = true, args[:1]
		}
		if install {
			if err := cobra.MaximumNArgs(1)(cmd, args); err != nil {
				return err
			}
			return installInit(cmd.OutOrStdout(), strings.Join(args, ""))
		}
		if len(args) == 0 {
			return cobra.ExactArgs(1)(cmd, args)
		}
		if len(args) > 1 {
			// A prompt, such as `tw init a git repo`. One word stays a shell
			// name: a typo in an rc file must fail, not open the TUI.
			return cmd.Root().RunE(cmd, append([]string{"init"}, args...))
		}
		kb := readKeybinding()
		switch args[0] {
		case "zsh":
			fmt.Print(zshSetup(kb))
		case "bash":
			fmt.Print(bashSetup(kb))
		case "fish":
			fmt.Print(fishSetup(kb))
		default:
			return unsupportedShell(args[0])
		}
		return nil
	},
}

func init() {
	initCmd.Flags().Bool("install", false, "Add the setup line to your shell's startup file")
}

func unsupportedShell(shell string) error {
	return fmt.Errorf("unsupported shell %q — supported: zsh, bash, fish", shell)
}

// readKeybinding returns the configured keybinding, defaulting to "^T".
func readKeybinding() string {
	cfgPath, err := config.DefaultConfigPath()
	if err != nil {
		return "^T"
	}
	cfg, exists, err := config.LoadConfig(cfgPath)
	if err != nil || !exists {
		return "^T"
	}
	if cfg.Settings.Keybinding != "" {
		return cfg.Settings.Keybinding
	}
	return "^T"
}

func zshSetup(binding string) string {
	return fmt.Sprintf(`# termwise shell integration
export TERMWISE_INVOKED_AS=tw
# The function keyword, because tw() would expand the alias when this is sourced
# again. noglob lets a prompt contain ? and *.
function tw {
    command termwise --session-id "$$" "$@"
}
alias tw='noglob tw'

_termwise_widget() {
    local _tw_result _tw_status
    zle -I
    _tw_result="$(printf '%%s' "$BUFFER" | command termwise --shell-widget --session-id "$$")"
    _tw_status=$?
    if [[ $_tw_status -ne 0 ]]; then
        zle reset-prompt
        return
    fi
    if [[ -n "$_tw_result" ]]; then
        BUFFER="$_tw_result"
        CURSOR=${#BUFFER}
    fi
    zle reset-prompt
}
zle -N _termwise_widget
# Remove any previous _termwise_widget binding before applying the configured one.
while IFS= read -r _tw_key; do
    bindkey -r "$_tw_key"
done < <(bindkey | awk '/_termwise_widget$/{gsub(/"/, "", $1); print $1}')
unset _tw_key
bindkey %s _termwise_widget
`, shQuote(binding))
}

func bashSetup(binding string) string {
	bashKey := keybinding.ToBash(binding)
	return fmt.Sprintf(`# termwise shell integration
export TERMWISE_INVOKED_AS=tw
tw() {
    command termwise --session-id "$$" "$@"
}

_termwise_widget() {
    local _tw_result _tw_status
    _tw_result="$(printf '%%s' "$READLINE_LINE" | command termwise --shell-widget --session-id "$$")"
    _tw_status=$?
    if [[ $_tw_status -ne 0 ]]; then
        return
    fi
    if [[ -n "$_tw_result" ]]; then
        READLINE_LINE="$_tw_result"
        READLINE_POINT=${#READLINE_LINE}
    fi
}
# Before bash 4 (macOS ships 3.2) bind -x can neither read nor change the typed
# line, so the widget would open empty and drop the command it returned.
if [[ ${BASH_VERSINFO[0]} -ge 4 ]]; then
    # Remove any previous _termwise_widget binding before applying the configured one.
    while IFS= read -r _tw_key; do
        bind -r "$_tw_key"
    done < <(bind -X 2>/dev/null | awk '/_termwise_widget/{gsub(/^"|":? .*/, ""); print}')
    unset _tw_key
    bind -x %s
fi
`, shQuote(`"`+readlineKeyseq(bashKey)+`": _termwise_widget`))
}

func fishSetup(binding string) string {
	// A binding with no fish 4 name gets the default rather than a broken bind
	// line: fish binds unrecognised text as a literal key sequence instead of
	// failing, which would silently steal those keystrokes.
	fishKey, ok := keybinding.ToFish(binding)
	if !ok {
		fishKey = "ctrl-t"
	}
	return fmt.Sprintf(`# termwise shell integration
set -gx TERMWISE_INVOKED_AS tw
function tw --description 'termwise'
    command termwise --session-id $fish_pid $argv
end

function _termwise_widget
    # string collect keeps a multi-line result as one value; $pipestatus[2] is
    # termwise's own exit code, since $status would be string collect's.
    set -l _tw_result (commandline | command termwise --shell-widget --session-id $fish_pid | string collect)
    set -l _tw_status $pipestatus[2]
    if test $_tw_status -ne 0
        commandline -f repaint
        return
    end
    if test -n "$_tw_result"
        commandline -r -- $_tw_result
    end
    commandline -f repaint
end

# Bind in vi insert mode too, which has its own table. Remove any previous
# _termwise_widget binding before applying the configured one.
for _tw_mode in default insert
    for _tw_key in (bind --user -M $_tw_mode | string replace -rf -- '^bind (?:-M \\S+ )?(\\S+) _termwise_widget$' '$1')
        bind -e -M $_tw_mode -- $_tw_key
    end
    bind -M $_tw_mode -- %s _termwise_widget
end
`, fishKey)
}

// shQuote single-quotes s for bash and zsh. The keybinding comes from the
// config file, and Alt+' is stored as \e' — pasted between bare single
// quotes it leaves one open, and the whole eval'd script then fails to
// parse, taking `tw` down with it.
func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// readlineKeyseq escapes key for use inside a double-quoted readline key
// sequence: a `"` (Alt+") would end it early, and a trailing lone backslash
// (Alt+\ is stored as \e\) would escape the closing quote.
func readlineKeyseq(key string) string {
	key = strings.ReplaceAll(key, `"`, `\"`)
	trailing := len(key) - len(strings.TrimRight(key, `\`))
	if trailing%2 == 1 {
		key += `\`
	}
	return key
}
