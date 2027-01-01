package runner

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/matteo-psnt/termwise/internal/agent"
	agenttools "github.com/matteo-psnt/termwise/internal/agent/tools"
	"github.com/matteo-psnt/termwise/internal/allowlist"
	"github.com/matteo-psnt/termwise/internal/catalog"
	"github.com/matteo-psnt/termwise/internal/config"
	"github.com/matteo-psnt/termwise/internal/history"
	"github.com/matteo-psnt/termwise/internal/systemprompt"
)

const (
	judgeTimeout = 10 * time.Second
	// askTimeout bounds a whole `tw ask` run. Single requests have no fixed
	// cap any more (a reasoning model can stream for a while), so the run as
	// a whole needs one: a script calling `tw ask` must not hang.
	askTimeout = 3 * time.Minute
	// askMaxSteps caps model round-trips in one `tw ask` run, so a model
	// stuck calling tools fails with a reason instead of at the timeout.
	askMaxSteps = 50
)

// Ask runs the non-interactive headless agent path used by `tw ask`.
func Ask(ctx context.Context, prompt string) error {
	// Before reading stdin, which a script may leave open: a setup problem
	// should be reported, not waited on.
	rt, err := resolveRuntime()
	if err != nil {
		return err
	}
	prompt, err = appendPromptStdin(prompt)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	output, err := runAsk(ctx, rt, prompt)
	logAskExchange(rt, prompt, output, err)
	if err != nil {
		return err
	}
	return writeFinalOutput(output, rt.isTTY, rt.theme)
}

func newAskSession(rt runtimeContext) *agent.Session {
	md, _ := catalog.Lookup(rt.providerName, rt.modelID)
	return agent.NewSession(agent.SessionConfig{
		Model:         rt.model,
		ProviderName:  rt.providerName,
		ModelID:       rt.modelID,
		System:        systemprompt.AgentHeadless(agenttools.HeadlessDefs, rt.env),
		Tools:         agenttools.HeadlessDefs,
		Effort:        config.EffectiveEffort(rt.providerName, rt.modelID, rt.providerCfg.Effort),
		ContextWindow: md.ContextWindow,
		NeedsApproval: allowlist.NeedsApproval,
		MaxSteps:      askMaxSteps,
	})
}

// runAsk drives one session run to its end. There is no one to ask, so
// commands the allowlist does not clear are left to the LLM judge.
func runAsk(ctx context.Context, rt runtimeContext, prompt string) (finalOutput, error) {
	for ev := range newAskSession(rt).Run(ctx, prompt) {
		switch ev := ev.(type) {
		case agent.NeedsApproval:
			ev.Reply <- headlessDecision(ctx, rt, ev.Command)
		case agent.Ask:
			ev.Reply <- "error: interactive ask tool is unavailable in `tw ask`; respond directly instead"
		case agent.Failed:
			return finalOutput{}, ev.Err
		case agent.Done:
			if ev.Proposal != "" {
				return finalOutput{Command: true, Content: ev.Proposal}, nil
			}
			text := strings.TrimSpace(ev.Text)
			if text == "" {
				return finalOutput{}, errors.New("agent returned no final response")
			}
			return finalOutput{Content: text}, nil
		}
	}
	if err := ctx.Err(); err != nil {
		return finalOutput{}, err
	}
	return finalOutput{}, errors.New("agent run ended without a response")
}

func headlessDecision(ctx context.Context, rt runtimeContext, command string) agent.Decision {
	if !rt.llmJudge {
		return agent.Decision{Reason: "error: command requires interactive approval and `tw ask` cannot run it because llm_judge is disabled"}
	}
	judgeCtx, cancel := context.WithTimeout(ctx, judgeTimeout)
	defer cancel()
	safe, err := agent.Judge(judgeCtx, rt.model, command)
	switch {
	case err != nil:
		return agent.Decision{Reason: "error: command requires approval and llm_judge failed to auto-approve it in `tw ask`"}
	case !safe:
		return agent.Decision{Reason: "error: command was not auto-approved by llm_judge in `tw ask`"}
	}
	return agent.Decision{Approved: true}
}

// logAskExchange records the turn so headless output can be reviewed later,
// the same way the TUI records its own. Best-effort: never blocks the result.
func logAskExchange(rt runtimeContext, prompt string, output finalOutput, runErr error) {
	cfgPath, err := config.DefaultConfigPath()
	if err != nil {
		return
	}
	e := history.Exchange{
		Prompt:   prompt,
		Kind:     history.ExchangeKindText,
		Response: output.Content,
		Provider: rt.providerName,
		Model:    rt.modelID,
	}
	if runErr != nil {
		e.Kind = history.ExchangeKindError
		e.Response = runErr.Error()
	} else if output.Command {
		e.Kind = history.ExchangeKindCommand
	}
	_ = history.NewExchangeLog(filepath.Dir(cfgPath)).Append(e)
}
