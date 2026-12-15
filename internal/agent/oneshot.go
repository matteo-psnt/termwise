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
