package gallery

import tea "charm.land/bubbletea/v2"

// cursor is a position in a list of n rows with a scrolling window of
// height rows, shared by the list-shaped variants.
type cursor struct {
	pos, top, n, height int
}

func (c cursor) move(d int) cursor {
	if c.n == 0 {
		return c
	}
	c.pos = min(max(c.pos+d, 0), c.n-1)
	return c.scroll()
}

// wrapMove moves with wrap-around, the way Crush and OpenCode lists do.
func (c cursor) wrapMove(d int) cursor {
	if c.n == 0 {
		return c
	}
	c.pos = (c.pos + d + c.n) % c.n
	return c.scroll()
}

func (c cursor) reset(n int) cursor {
	c.n = n
	c.pos = min(c.pos, max(n-1, 0))
	return c.scroll()
}

func (c cursor) scroll() cursor {
	if c.height <= 0 {
		return c
	}
	if c.pos < c.top {
		c.top = c.pos
	}
	if c.pos >= c.top+c.height {
		c.top = c.pos - c.height + 1
	}
	c.top = max(min(c.top, c.n-c.height), 0)
	return c
}

// window returns the visible row range [from, to).
func (c cursor) window() (int, int) {
	if c.height <= 0 || c.n <= c.height {
		return 0, c.n
	}
	return c.top, min(c.top+c.height, c.n)
}

// navKey moves the cursor for the usual list keys and reports whether the
// key was one of them.
func navKey(c cursor, msg tea.KeyPressMsg, wrap bool) (cursor, bool) {
	mv := c.move
	if wrap {
		mv = c.wrapMove
	}
	switch msg.String() {
	case "up", "ctrl+p":
		return mv(-1), true
	case "down", "ctrl+n":
		return mv(+1), true
	case "pgup":
		return c.move(-max(c.height, 5)), true
	case "pgdown":
		return c.move(max(c.height, 5)), true
	case "home":
		return c.move(-c.n), true
	case "end":
		return c.move(c.n), true
	}
	return c, false
}
