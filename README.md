# termwise

A terminal assistant for command generation and quick answers. Describe what you
want; get the command, or the answer, without leaving the shell.

It checks before it answers — what's installed, how it got there, what's in the
repo — and then **proposes** the command rather than running it.

![The interactive loop](assets/agent.gif)

Full coding agents are powerful but heavy. Spinning one up to remember a `find`
flag or ask one question about the repo you're standing in is overkill. termwise
is built for the gap between "google it" and "start an agent session."

---

## Install

```bash
brew trust matteo-psnt/tap
brew install matteo-psnt/tap/termwise
```

macOS and Linux, Intel and Apple Silicon. The `brew trust` line is not optional
— Homebrew 7 refuses formulae from third-party taps until you trust them, and
the error it gives without it (`invalid syntax in tap`) points at the wrong
thing entirely.

With Go 1.26+ instead:

```bash
go install github.com/matteo-psnt/termwise/cmd/termwise@latest
```

This installs to `$(go env GOPATH)/bin` — usually `~/go/bin` — which is **not**
on `PATH` by default. If `termwise --version` comes back "command not found",
that is why. Add it once:

```bash
export PATH="$HOME/go/bin:$PATH"     # ~/.zshrc or ~/.bashrc
```

```fish
fish_add_path ~/go/bin               # persists on its own, no rc edit
```

Then start a new shell. (`$HOME/go/bin` rather than `$(go env GOPATH)/bin`
because an rc file runs on every shell start and that would fork `go` each
time. If you have moved your `GOPATH`, use the real path.)

Or take a binary straight from the
[releases page](https://github.com/matteo-psnt/termwise/releases/latest) and put
it anywhere on your `PATH`.

Every route installs one binary, `termwise`. `tw` arrives with the shell
integration below.

## Shell setup

`tw` is a shell function, not a second binary — it has to be, because Ctrl+T
edits your shell's input buffer and the wrapper tags each terminal's session
with its PID. So it does not exist until you add the integration and start a
new shell.

```bash
termwise init --install
```

This adds one line to the startup file of the shell in `$SHELL` and says which
file it changed. For another shell, name it: `termwise init fish --install`.

Or add the line yourself:

```bash
eval "$(termwise init zsh)"     # ~/.zshrc
eval "$(termwise init bash)"    # ~/.bashrc, or ~/.bash_profile on macOS
termwise init fish | source     # ~/.config/fish/config.fish
```

Then open a new terminal — `tw` is not defined in the one you already have.

That gives you the `tw` function and binds Ctrl+T. The key needs bash 4 or newer,
so with the bash 3.2 that macOS ships you get `tw` without it. `termwise` on its
own works without any of this; you just type the longer name and lose the widget.

Then pick a provider:

```bash
tw config
```

First run walks you through provider, model and theme, and where the API key
comes from — an environment variable, a command, or the system keychain.
Anthropic, OpenAI, Groq, DeepSeek and OpenRouter are built in, plus **Ollama** if
you'd rather nothing left the machine. Model lists come from the providers
themselves, so new models show up without a termwise release.

Or sign in in the browser instead of pasting a key:

```bash
tw login chatgpt      # use your ChatGPT plan instead of API billing
tw login openrouter   # OpenRouter issues a key for you
```

Sign-ins are kept in the system keychain. `tw logout chatgpt` signs out of
ChatGPT.

---

## What it does

### Ctrl+T — from your shell prompt

Type the intent where the command would have gone, press **Ctrl+T**, and the
finished command comes back in your buffer, ready to edit or run.

![The shell widget](assets/widget.gif)

### It proposes; you decide

Ask for something destructive and nothing is destroyed. The agent looks, works
out the command, and hands it to you. `e` opens it for editing first.

![Review before running](assets/review.gif)

`bash` is restricted to read-only commands and temp-directory scratch, so
anything that would change your machine can only ever be *proposed*. There is no
path where termwise edits your files.

### `tw explain` — the other direction

Every other entry point turns intent into a command. This one goes back: give it
a command and it breaks down the binary, each flag, and how the pieces chain —
checking `man` and `--help` rather than guessing, and leading with the damage
when there is any.

![Explaining a command](assets/explain.gif)

```bash
tw explain tar -xzf backup.tgz
tw explain 'awk -F: "{print $1}" /etc/passwd'
tw explain              # asks which command to explain
fc -ln -1 | tw explain  # explains the one you just ran
```

It's given no command tool at all, so it can only explain — it will never hand
you something new to run.

### `@` — point at a file

Type `@` and Tab through the project. Directories complete with a trailing `/`
and reopen on their contents, so descending a tree is one keystroke per level;
dotfiles stay out of the way unless you type the leading dot yourself.

![Path completion](assets/paths.gif)

The `@` survives into the prompt — the agent is told an `@`-prefixed path is
something you're pointing at, so it reads the file before answering. That works
in `tw ask` and `tw explain` too, where there's no dropdown to help you type it.

### `tw ask` — headless

One shot, straight to stdout, no TUI. Good for piping and quick lookups.

![Headless ask](assets/ask.gif)

Anything piped in becomes context for the question:

![Piping a diff in](assets/pipe.gif)

### Settings apply as you move

`/theme` repaints the whole interface under you, so you pick by looking rather
than by guessing. `/model`, `/effort` and `/config` work the same way.

Themes: Terminal (the default, which uses your terminal's own colours),
Catppuccin, Tokyo Night, Gruvbox, Rosé Pine, Solarized, One, Nord, Dracula,
Kanagawa, Everforest, Nightfox and GitHub. Each picks its light or dark version
from your terminal's background, and colours replies and code blocks as well as
the interface.

![Theme picker](assets/theme.gif)

![Settings](assets/config.gif)

---

## Principles

- **Verified, not guessed** — it checks what's installed and where a binary came
  from before proposing anything. This is what stops `npm uninstall` for a
  Homebrew-installed binary, or an `rg` command on a machine without ripgrep.
- **Read-only by default** — it never edits your files; `bash` is limited to
  read-only commands and temp-directory scratch, and anything else needs your
  approval.
- **Terminal-native** — accepted commands land in your shell buffer from the
  widget, or on your clipboard from `tw`, over SSH too if your terminal allows it;
  headless runs print to stdout and pipe like anything else.
- **Minimal** — open the TUI when you want the context, use `tw ask` when you
  just want the answer.
- **Local** — one binary, your own API keys or ChatGPT plan, and logs that
  never leave `~/.config/termwise/`.

## What it knows about your machine

The agent is given your OS, shell, working directory, detected project type, git
branch and state, and — importantly — which package managers and CLI tools you
actually have installed.

Recent shell history is **off by default**, because history can contain secrets
typed inline. Turn it on with `tw config` → Shell context.

## Entry points

```bash
tw                                # open the TUI
tw undo my last commit but keep the changes
tw ask how do I run the dev server here
tw explain 'git reset --hard HEAD~1'
tw --resume                       # pick the last session back up
git diff | tw ask summarise this
```

Prompts don't need quotes unless they contain something your shell acts on, such
as an apostrophe, `|`, `>`, `;`, `&`, `$` or parentheses, or `*` in bash and fish.
termwise's own flags go before the prompt: everything after its first word is sent
as written, so `tw what does tar -xzf do` works.

Every one of them runs the same agent loop, reading files, searching code and
running read-only commands to check facts before it answers.

## Logs

Local only, under `~/.config/termwise/`:

| File | Contents |
|---|---|
| `config.toml` | Provider, model, and settings |
| `recent-models.json` | Models you've used, listed first in `/model` |
| `catalog.json` | Cached model list |
| `prompt-history.jsonl` | Prompts you've typed, for up-arrow recall |
| `exchanges.jsonl` | Completed turns — prompt, response, tools used, model |
| `sessions-v2/` | Full conversations, for `--resume` |

## Building from source

```bash
go install ./cmd/termwise/...
```
