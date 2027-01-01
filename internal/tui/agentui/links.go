package agentui

import (
	"os/exec"
	"regexp"
	"runtime"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// urlRegex matches bare http(s) URLs, stopping at whitespace or common
// boundary punctuation. The last character can't be one that ends a sentence:
// in "see https://example.com/a." the dot is not part of the URL.
var urlRegex = regexp.MustCompile(`https?://[^\s"'<>()\[\]]*[^\s"'<>()\[\].,;:!?]`)

// linkPosition describes one URL occurrence within rendered viewport content.
type linkPosition struct {
	URL    string
	Line   int // 0-indexed line in the full content (not viewport-relative)
	StartX int // 0-indexed visible column where the URL starts
	EndX   int // exclusive visible column
}

// findLinks scans the rendered content (joined with \n) and returns every
// URL occurrence's location, indexed by content line and visible column.
func findLinks(content string) []linkPosition {
	var out []linkPosition
	for i, line := range strings.Split(content, "\n") {
		plain := ansi.Strip(line)
		for _, idx := range urlRegex.FindAllStringIndex(plain, -1) {
			out = append(out, linkPosition{
				URL:    plain[idx[0]:idx[1]],
				Line:   i,
				StartX: lipgloss.Width(plain[:idx[0]]),
				EndX:   lipgloss.Width(plain[:idx[1]]),
			})
		}
	}
	return out
}

// openURL opens url in the system default browser. Best-effort; errors are
// swallowed by the caller since opening a URL is a side-effect-only action.
func openURL(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		return nil
	}
	return cmd.Start()
}
