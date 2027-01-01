package keybinding

import "testing"

func TestReserved(t *testing.T) {
	for _, kb := range []string{"^M", "^J", "^I", "^[", "^H", "^?", "^C", "^D", "^Z", "^S", "^Q", `\e[`, `\eO`} {
		if Reserved(kb) == "" {
			t.Errorf("%s is free to use", kb)
		}
	}
	// F1 and Up start with a reserved prefix but are keys of their own.
	for _, kb := range []string{"^T", "^K", "^G", "^@", `\ef`, `\eo`, `\e^M`, `\eOP`, `\e[A`, `\e[15~`} {
		if why := Reserved(kb); why != "" {
			t.Errorf("%s is refused: %s", kb, why)
		}
	}
}
