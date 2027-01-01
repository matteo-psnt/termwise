package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"charm.land/fantasy"

	"github.com/matteo-psnt/termwise/internal/agent/tools"
	"github.com/matteo-psnt/termwise/internal/provider"
)

// deniedResult is what the model is told when the user turns a command down.
const deniedResult = "User denied this command."

// runState is the per-run glue between fantasy's tool calls and the session's
// event stream: approval, ask and the proposed command all go through it.
type runState struct {
	cfg  SessionConfig
	emit func(Event) bool

	mu       sync.Mutex
	proposal string
	// ran describes the commands run in the step under way. The history only
	// gets a step once it finishes, so a run that ends before then would
	// leave the model unaware of what they changed.
	ran []string
}

// tools wraps each configured tool definition as a fantasy tool. The
// definitions (descriptions and schemas) are passed through unchanged.
func (rs *runState) tools() []fantasy.AgentTool {
	out := make([]fantasy.AgentTool, 0, len(rs.cfg.Tools))
	for _, def := range rs.cfg.Tools {
		t := &agentTool{def: def}
		switch def.Name {
		case tools.BashDef.Name:
			t.run = rs.runBash
		case tools.AskDef.Name:
			t.run = rs.runAsk
		case tools.CommandDef.Name:
			t.run = rs.runCommand
		default:
			// read, grep and glob only read, so they may run side by side.
			t.parallel = true
			t.run = runExecutor
		}
		out = append(out, t)
	}
	return out
}

func (rs *runState) runBash(ctx context.Context, tc provider.ToolCall) (fantasy.ToolResponse, error) {
	cmd := tools.BashCommand(tc)
	if rs.cfg.NeedsApproval != nil && rs.cfg.NeedsApproval(cmd) {
		reply := make(chan Decision, 1)
		if !rs.emit(NeedsApproval{ID: tc.ID, Command: cmd, Reply: reply}) {
			return fantasy.ToolResponse{}, ctx.Err()
		}
		var d Decision
		select {
		case d = <-reply:
		case <-ctx.Done():
			return fantasy.ToolResponse{}, ctx.Err()
		}
		if !d.Approved {
			reason := d.Reason
			if reason == "" {
				reason = deniedResult
			}
			return fantasy.NewTextErrorResponse(reason), nil
		}
	}
	if err := ctx.Err(); err != nil {
		return fantasy.ToolResponse{}, err // cancelled before it could start
	}
	r := tools.ExecuteBash(ctx, tc)
	outcome := r.Content
	if ctx.Err() != nil {
		outcome = "stopped before it finished; it may have done part of its work"
	}
	rs.mu.Lock()
	rs.ran = append(rs.ran, cmd+"\n"+outcome)
	rs.mu.Unlock()
	return toResponse(r), nil
}

// takeRan returns the commands run since it was last called.
func (rs *runState) takeRan() []string {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	ran := rs.ran
	rs.ran = nil
	return ran
}

func (rs *runState) runAsk(ctx context.Context, tc provider.ToolCall) (fantasy.ToolResponse, error) {
	q, opts, multi := tools.AskInput(tc)
	reply := make(chan string, 1)
	if !rs.emit(Ask{ID: tc.ID, Question: q, Options: opts, MultiSelect: multi, Reply: reply}) {
		return fantasy.ToolResponse{}, ctx.Err()
	}
	select {
	case answer := <-reply:
		return fantasy.NewTextResponse(answer), nil
	case <-ctx.Done():
		return fantasy.ToolResponse{}, ctx.Err()
	}
}

// runCommand surfaces the proposed command and ends the turn: the user, not
// the model, decides what happens next.
func (rs *runState) runCommand(_ context.Context, tc provider.ToolCall) (fantasy.ToolResponse, error) {
	content := strings.TrimSpace(tools.CommandContent(tc))
	rs.mu.Lock()
	rs.proposal = content
	rs.mu.Unlock()
	rs.emit(Proposal{Command: content})
	resp := fantasy.NewTextResponse("ok")
	resp.StopTurn = true
	return resp, nil
}

func runExecutor(ctx context.Context, tc provider.ToolCall) (fantasy.ToolResponse, error) {
	step, ok := tools.StepFor(tc)
	if !ok || step.Execute == nil {
		return fantasy.NewTextErrorResponse(fmt.Sprintf("unknown tool %q", tc.Name)), nil
	}
	return toResponse(step.Execute(ctx, tc)), nil
}

func toResponse(r provider.ToolResult) fantasy.ToolResponse {
	if r.IsError {
		return fantasy.NewTextErrorResponse(r.Content)
	}
	return fantasy.NewTextResponse(r.Content)
}

// agentTool adapts one of termwise's tool definitions to fantasy.AgentTool.
type agentTool struct {
	def      provider.ToolDef
	parallel bool
	run      func(context.Context, provider.ToolCall) (fantasy.ToolResponse, error)
	opts     fantasy.ProviderOptions
}

func (t *agentTool) Info() fantasy.ToolInfo {
	props, _ := t.def.InputSchema["properties"].(map[string]any)
	return fantasy.ToolInfo{
		Name:        t.def.Name,
		Description: t.def.Description,
		Parameters:  props,
		Required:    requiredFields(t.def.InputSchema),
		Parallel:    t.parallel,
	}
}

func (t *agentTool) Run(ctx context.Context, call fantasy.ToolCall) (fantasy.ToolResponse, error) {
	tc, err := toToolCall(call.ID, call.Name, call.Input)
	if err != nil {
		return fantasy.NewTextErrorResponse(err.Error()), nil
	}
	return t.run(ctx, tc)
}

func (t *agentTool) ProviderOptions() fantasy.ProviderOptions        { return t.opts }
func (t *agentTool) SetProviderOptions(opts fantasy.ProviderOptions) { t.opts = opts }

func requiredFields(schema map[string]any) []string {
	switch v := schema["required"].(type) {
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func toToolCall(id, name, input string) (provider.ToolCall, error) {
	args := map[string]any{}
	if strings.TrimSpace(input) != "" {
		if err := json.Unmarshal([]byte(input), &args); err != nil {
			return provider.ToolCall{}, fmt.Errorf("invalid tool input: %w", err)
		}
	}
	return provider.ToolCall{ID: id, Name: name, Input: args}, nil
}

// toolDetail is the one-line summary of a call for the UI.
func toolDetail(tc fantasy.ToolCallContent) string {
	call, err := toToolCall(tc.ToolCallID, tc.ToolName, tc.Input)
	if err != nil {
		return ""
	}
	return tools.Detail(call)
}

func resultText(r fantasy.ToolResultContent) (string, bool) {
	switch v := r.Result.(type) {
	case fantasy.ToolResultOutputContentText:
		return v.Text, false
	case fantasy.ToolResultOutputContentError:
		if v.Error != nil {
			return v.Error.Error(), true
		}
		return "error", true
	case fantasy.ToolResultOutputContentMedia:
		return v.Text, false
	}
	return "", false
}

func displayResult(name, content string) string {
	return tools.DisplayResult(name, content)
}

// Context trimming. contextFraction is how full the window may get before
// the oldest tool output is replaced with a placeholder; tool output is what
// grows a conversation fastest and is the cheapest to fetch again.
const (
	contextFraction = 0.70
	charsPerToken   = 4
	droppedOutput   = "[output dropped — conversation too long. Run the tool again if you still need it.]"
)

// dropOldToolOutput replaces tool results until the conversation is
// estimated to fit. Results whose call IDs are already in dropped are always
// replaced; then, if used (the real context size the provider last reported)
// is over the limit, the oldest remaining results are replaced and added to
// dropped. Only how much to drop is estimated. The input is not modified.
func dropOldToolOutput(msgs []fantasy.Message, used, window int, dropped map[string]bool) []fantasy.Message {
	excessChars := 0
	if window > 0 && used > 0 {
		if limit := int(float64(window) * contextFraction); used > limit {
			excessChars = (used - limit) * charsPerToken
		}
	}
	if excessChars <= 0 && len(dropped) == 0 {
		return msgs
	}

	out := make([]fantasy.Message, len(msgs))
	copy(out, msgs)
	for i := range out {
		if out[i].Role != fantasy.MessageRoleTool {
			continue
		}
		var parts []fantasy.MessagePart
		for j, p := range out[i].Content {
			tr, ok := fantasy.AsMessagePart[fantasy.ToolResultPart](p)
			if !ok {
				continue
			}
			text, isText := tr.Output.(fantasy.ToolResultOutputContentText)
			if isText && text.Text == droppedOutput {
				continue
			}
			switch {
			case dropped[tr.ToolCallID]:
			case excessChars > 0 && isText:
				excessChars -= len(text.Text) - len(droppedOutput)
				dropped[tr.ToolCallID] = true
			default:
				continue
			}
			if parts == nil {
				parts = make([]fantasy.MessagePart, len(out[i].Content))
				copy(parts, out[i].Content)
			}
			tr.Output = fantasy.ToolResultOutputContentText{Text: droppedOutput}
			parts[j] = tr
		}
		if parts != nil {
			out[i].Content = parts
		}
	}
	return out
}
