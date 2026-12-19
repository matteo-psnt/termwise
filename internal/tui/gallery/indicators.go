package gallery

import "time"

// indicators are the marks design E draws its rows with. An empty mark
// leaves the row indented with no mark.
type indicators struct {
	name     string
	think    string   // reasoning, streaming and folded
	toolDone string   // a finished tool
	toolRun  string   // a tool still running
	answer   string   // the reply
	queued   string   // a message waiting for the turn to end
	spin     []string // the working line
	every    time.Duration
}

var indicatorSets = []indicators{
	{
		name: "chosen", think: "∴", toolDone: "•", toolRun: "◦", answer: "", queued: "↳",
		spin: []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}, every: 80 * time.Millisecond,
	},
	{
		name: "today", think: "✻", toolDone: "⏺", toolRun: "⏺", answer: "◆", queued: "↳",
		spin: []string{"⣾", "⣽", "⣻", "⢿", "⡿", "⣟", "⣯", "⣷"}, every: 100 * time.Millisecond,
	},
	{
		name: "dots", think: "◦", toolDone: "•", toolRun: "◦", answer: "•", queued: "◦",
		spin: []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}, every: 80 * time.Millisecond,
	},
	{
		name: "checks", think: "∴", toolDone: "✓", toolRun: "·", answer: "", queued: "+",
		spin: []string{"◐", "◓", "◑", "◒"}, every: 150 * time.Millisecond,
	},
	{
		name: "arrows", think: "~", toolDone: "▸", toolRun: "▹", answer: "", queued: "»",
		spin: []string{"▹", "▸"}, every: 400 * time.Millisecond,
	},
	{
		name: "quiet", think: "", toolDone: "·", toolRun: "·", answer: "", queued: "·",
		spin: []string{"∙", "●", "∙", " "}, every: 250 * time.Millisecond,
	},
}

// mark returns m followed by a space, or two spaces for an empty mark, so
// the text after it lines up whatever the set.
func mark(m string) string {
	if m == "" {
		return "  "
	}
	return m + " "
}
