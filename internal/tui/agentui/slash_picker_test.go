package agentui

import (
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/matteo-psnt/termwise/internal/theme"
)

func press(p slashPicker, keys ...string) (slashPicker, pickResult) {
	var res pickResult
	for _, k := range keys {
		var msg tea.KeyPressMsg
		switch k {
		case "enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "esc":
			msg = tea.KeyPressMsg{Code: tea.KeyEscape}
		case "down":
			msg = tea.KeyPressMsg{Code: tea.KeyDown}
		case "right":
			msg = tea.KeyPressMsg{Code: tea.KeyRight}
		case "backspace":
			msg = tea.KeyPressMsg{Code: tea.KeyBackspace}
		default:
			msg = tea.KeyPressMsg{Code: rune(k[0]), Text: k}
		}
		p, res = p.Update(msg)
	}
	return p, res
}

// letters is a list long enough to have a filter: aa to az.
func letters() []slashOption {
	var out []string
	for c := 'a'; c <= 'z'; c++ {
		out = append(out, "a"+string(c))
	}
	return simpleOptions(out)
}

func TestSlashPickerFilterNarrowsAndPicks(t *testing.T) {
	p := newSlashPicker("/theme", "Theme", "", letters(), "aa")
	p, _ = press(p, "/", "a", "k")
	if got := p.focused(); got != "ak" {
		t.Fatalf("filter 'ak' is on %q", got)
	}
	_, res := press(p, "enter")
	if !res.submitted || res.value != "ak" {
		t.Errorf("enter = %+v, want submitted ak", res)
	}
}

// s picks for the session, except in the filter, where it is a letter.
func TestSlashPickerSessionKeyIsTextInTheFilter(t *testing.T) {
	p := newSlashPicker("/model", "Model", "", simpleOptions([]string{"aa"}), "aa")
	p.more, p.session = letters(), true
	p, res := press(p, "j", "enter", "/", "a", "s")
	if res.session || p.focused() != "as" {
		t.Fatalf("s in the filter = %+v, on %q", res, p.focused())
	}
	if view := ansi.Strip(p.View(newRenderer(true, theme.Get(theme.DefaultName), 80))); strings.Contains(view, "this session") {
		t.Errorf("the filter still offers s:\n%s", view)
	}
	if _, res = press(p, "enter"); res.value != "as" {
		t.Errorf("enter = %+v, want as", res)
	}
}

func TestSlashPickerSessionKey(t *testing.T) {
	p := newSlashPicker("/effort", "Effort", "", simpleOptions([]string{"low", "medium", "high"}), "medium")
	p.slider, p.session = true, true
	_, res := press(p, "right", "s")
	if !res.session || res.submitted || res.value != "high" {
		t.Errorf("right, s = %+v, want session high", res)
	}
}

// Without session, s is an ordinary key, and digits pick a row directly.
func TestSlashPickerDigitsPick(t *testing.T) {
	p := newSlashPicker("/x", "X", "", simpleOptions([]string{"a", "b", "c"}), "a")
	if _, res := press(p, "s"); res.submitted || res.session {
		t.Errorf("s without session = %+v, want nothing", res)
	}
	if _, res := press(p, "3"); !res.submitted || res.value != "c" {
		t.Errorf("3 = %+v, want submitted c", res)
	}
}

func TestSlashPickerMoreOpensFullListAndEscGoesBack(t *testing.T) {
	p := newSlashPicker("/model", "Model", "", simpleOptions([]string{"a/1"}), "a/1")
	p.more = simpleOptions([]string{"a/1", "a/2", "b/1"})
	p, res := press(p, "down", "enter")
	if res.submitted || !p.moreOpen || len(p.rows()) != 3 {
		t.Fatalf("enter on more: open=%v rows=%d res=%+v", p.moreOpen, len(p.rows()), res)
	}
	p, _ = press(p, "esc")
	if p.moreOpen || p.rows()[p.list.At].Label != moreLabel {
		t.Errorf("esc from full list: open=%v cursor on %q", p.moreOpen, p.rows()[p.list.At].Label)
	}
}

func TestSlashPickerViewIsLookB(t *testing.T) {
	r := newRenderer(true, theme.Get(theme.DefaultName), 80)
	p := newSlashPicker("/theme", "Theme", "", simpleOptions([]string{"default", "ocean"}), "default")
	got := ansi.Strip(p.View(r))
	for _, want := range []string{"  Theme", "› 1. default (current)", "  2. ocean"} {
		if !strings.Contains(got, want) {
			t.Errorf("view missing %q:\n%s", want, got)
		}
	}
}

func TestTokensLabel(t *testing.T) {
	for n, want := range map[int]string{200_000: "200K", 1_000_000: "1M", 1_048_576: "1M", 1_100_000: "1.1M"} {
		if got := tokensLabel(n); got != want {
			t.Errorf("tokensLabel(%d) = %q, want %q", n, got, want)
		}
	}
}

// Once the list has scrolled past row 1, its digit no longer picks it.
func TestSlashPickerDigitsOnlyPickRowsOnScreen(t *testing.T) {
	var opts []slashOption
	for i := range 30 {
		opts = append(opts, slashOption{Label: strconv.Itoa(i), Value: strconv.Itoa(i)})
	}
	p := newSlashPicker("/x", "X", "", opts, "")
	for range 25 {
		p, _ = p.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	if _, res := p.Update(tea.KeyPressMsg{Code: '1', Text: "1"}); res.submitted {
		t.Errorf("1 picked row %q while it was scrolled away", res.value)
	}
}
