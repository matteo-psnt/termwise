package gallery

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// modelPi is Pi's model selector: an inline list framed by two full-width
// rules (here the input area's own separators), a search field, a scope toggle between configured providers and
// every model the catalog knows, and a position counter instead of a
// scrollbar.
type modelPi struct {
	search lineInput
	all    bool
	list   []fxEntry
	c      cursor
}

func newModelPi() variant {
	v := modelPi{c: cursor{height: 8}}
	return v.refilter(true)
}

func (v modelPi) refilter(keepCurrent bool) modelPi {
	v.list = v.list[:0]
	for _, p := range fxProviders() {
		if !v.all && !p.configured() {
			continue
		}
		for _, m := range p.Models {
			if v.search.value == "" || fuzzy(m.Name+" "+m.ID+" "+p.Name, v.search.value) {
				v.list = append(v.list, fxEntry{P: p, M: m})
			}
		}
	}
	v.c = v.c.reset(len(v.list))
	if keepCurrent {
		for i, e := range v.list {
			if e.current() {
				v.c.pos = i
			}
		}
	} else {
		v.c.pos = 0
	}
	v.c = v.c.scroll()
	return v
}

func (v modelPi) update(msg tea.Msg) (variant, tea.Cmd, *outcome) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return v, nil, nil
	}
	if c, moved := navKey(v.c, key, true); moved {
		v.c = c
		return v, nil, nil
	}
	switch key.String() {
	case "esc":
		return v, nil, done("cancelled")
	case "shift+right", "alt+s":
		v.all = !v.all
		return v.refilter(false), nil, nil
	case "enter":
		if len(v.list) > 0 {
			return v, nil, done("model: " + v.list[v.c.pos].key() + " (this session)")
		}
		return v, nil, nil
	case "ctrl+s":
		if len(v.list) > 0 {
			return v, nil, done("model: " + v.list[v.c.pos].key() + " (set as default)")
		}
		return v, nil, nil
	}
	if s, changed := v.search.key(key); changed {
		v.search = s
		return v.refilter(false), nil, nil
	}
	return v, nil, nil
}

func (v modelPi) view(k kit, w, h int) string {
	var b strings.Builder
	scope := k.Accent.Render("configured") + k.Faint.Render(" | all")
	if v.all {
		scope = k.Faint.Render("configured | ") + k.Accent.Render("all")
	}
	b.WriteString(" " + k.Faint.Render("Scope: ") + scope + k.Faint.Render("  (shift+→ to switch)") + "\n")
	b.WriteString(" " + k.Accent.Render("› ") + v.search.render(k, "search models", true) + "\n\n")
	c := fit(v.c, h-7)
	from, to := c.window()
	for i := from; i < to; i++ {
		b.WriteString(v.line(k, v.list[i], i == v.c.pos, w) + "\n")
	}
	for i := to - from; i < c.height; i++ {
		b.WriteString("\n")
	}
	if len(v.list) == 0 {
		b.WriteString(k.Faint.Render("  No models match.") + "\n")
	} else {
		b.WriteString(k.Faint.Render("  ("+strconv.Itoa(v.c.pos+1)+"/"+strconv.Itoa(len(v.list))+")") + "\n")
		e := v.list[v.c.pos]
		b.WriteString(k.Faint.Render("  Model Name: "+e.M.ID+" · "+strings.Join(nonEmpty(ctxLabel(e.M.ContextWindow)+" context", priceLabel(e.M.Pricing)), " · ")) + "\n")
	}
	b.WriteString(k.Faint.Render("  enter to select · ctrl+s to set as default · esc to cancel"))
	return b.String()
}

func (modelPi) line(k kit, e fxEntry, focused bool, w int) string {
	arrow := "  "
	if focused {
		arrow = k.Accent.Render("→ ")
	}
	check := "  "
	if e.current() {
		check = k.Success.Render("✓ ")
	}
	name := e.M.Name
	if focused {
		name = k.Accent.Render(name)
	}
	badge := k.Faint.Render(" [" + e.P.Name + "]")
	if !e.P.configured() {
		badge += k.Faint.Render(" · not set up")
	}
	return truncate(" "+arrow+check+name+badge, w)
}
