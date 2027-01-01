package agent

// Event is one thing that happened during Session.Run, in the order it
// happened. The TUI and `tw ask` are both just consumers of this stream.
type Event interface{ isEvent() }

// TextDelta is a chunk of the model's visible reply.
type TextDelta struct{ Text string }

// ThinkingDelta is a chunk of the model's reasoning, when the provider shows it.
type ThinkingDelta struct{ Text string }

// ThinkingDone marks the end of one reasoning block.
type ThinkingDone struct{}

// ToolStart reports a tool call the model made, before it runs. Detail is
// the one-line summary shown in the UI (the bash command, the read path).
type ToolStart struct {
	ID, Name, Detail string
}

// ToolEnd reports a finished tool call. Output is already formatted for
// display; the model receives the raw result.
type ToolEnd struct {
	ID, Name, Output string
	IsError          bool
}

// NeedsApproval asks the consumer whether a bash command the allowlist did
// not clear may run. The consumer decides how: the TUI runs the safety judge
// and then asks the user, `tw ask` runs the judge alone. The run blocks until
// a Decision is sent on Reply or the run's context ends; Reply is buffered,
// so sending never blocks.
type NeedsApproval struct {
	ID, Command string
	Reply       chan<- Decision
}

// Decision answers NeedsApproval. Reason is the tool error the model sees
// when the command is not approved; empty means "User denied this command."
type Decision struct {
	Approved bool
	Reason   string
}

// Ask relays the model's ask tool. The run blocks until the answer is sent on
// Reply (buffered) or the run's context ends.
type Ask struct {
	ID, Question string
	Options      []string
	MultiSelect  bool
	Reply        chan<- string
}

// Proposal is the command the model proposed with the command tool. The run
// ends after the step that proposed it.
type Proposal struct{ Command string }

// Usage reports token use after each model step. ContextTokens is what the
// last request actually sent — input plus cache reads and writes — which is
// what counts against the context window.
type Usage struct {
	Input, Output, CacheRead, CacheWrite int
	ContextTokens                        int
}

// Retrying reports that a model response broke off and is being asked for
// again: text since the last tool call will be sent once more.
type Retrying struct{}

// Done ends a successful run. Text is the reply from the final step;
// Proposal is set when the run ended on a proposed command.
type Done struct {
	Text     string
	Proposal string
	Turns    int
	Tools    []string
}

// Failed ends a run that hit an error other than cancellation. Cancelled runs
// end with the channel closing and no terminal event.
type Failed struct{ Err error }

func (TextDelta) isEvent()     {}
func (ThinkingDelta) isEvent() {}
func (ThinkingDone) isEvent()  {}
func (ToolStart) isEvent()     {}
func (ToolEnd) isEvent()       {}
func (NeedsApproval) isEvent() {}
func (Ask) isEvent()           {}
func (Proposal) isEvent()      {}
func (Usage) isEvent()         {}
func (Retrying) isEvent()      {}
func (Done) isEvent()          {}
func (Failed) isEvent()        {}
