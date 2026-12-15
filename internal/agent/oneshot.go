package agent

import (
	"context"
	"strings"

	"charm.land/fantasy"

	"github.com/matteo-psnt/termwise/internal/provider"
)

// Complete sends one system prompt and one user message, with no tools and no
// reasoning, and returns the reply text. Used for the safety judge and the
// next-prompt suggestion, where a fast short answer is the point.
func Complete(ctx context.Context, model fantasy.LanguageModel, system, prompt string, maxTokens int64) (string, error) {
	call := fantasy.Call{
		Prompt: fantasy.Prompt{
			fantasy.NewSystemMessage(system),
			fantasy.NewUserMessage(prompt),
		},
	}
	if maxTokens > 0 {
		call.MaxOutputTokens = &maxTokens
	}
	resp, err := model.Generate(ctx, call)
	if err != nil {
		return "", provider.MapError(err)
	}
	return strings.TrimSpace(resp.Content.Text()), nil
}

const judgeSystemPrompt = `You are a safety classifier for bash commands. Respond with exactly one word: safe or unsafe.

A command is SAFE only if it is either strictly read-only or writes only transient scratch output to a temp location.
Examples of SAFE commands: ls, cat, grep, git status, git log, git diff, find, ps, df, du, echo, pwd, printf ok > /tmp/out.txt, rg TODO . > /tmp/matches.txt.
Temp-write SAFE commands are limited to obvious temp roots such as /tmp, /private/tmp, or the system temp directory. Treat relative paths, ~ paths, and anything not plainly inside those temp roots as unsafe.

A command is UNSAFE if it could modify files, git state, processes, network state, or any system state.
Examples of UNSAFE commands: git reset, git commit, git push, git checkout, rm, mv, cp, mkdir, chmod, kill, curl, wget, printf ok > out.txt, printf ok > ~/out.txt, any command with a write flag outside approved temp locations.

When in doubt, respond unsafe.`

// Judge asks the model whether a bash command is safe to run without asking
// the user. Any error counts as unsafe at the call site.
func Judge(ctx context.Context, model fantasy.LanguageModel, command string) (bool, error) {
	reply, err := Complete(ctx, model, judgeSystemPrompt,
		"Is this command read-only and safe to auto-execute?\n\n"+command, 16)
	if err != nil {
		return false, err
	}
	return strings.ToLower(reply) == "safe", nil
}
