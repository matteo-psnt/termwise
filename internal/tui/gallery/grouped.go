package gallery

import "strings"

// row is a line in a grouped model list: a section header or a model.
type row struct {
	header string
	e      fxEntry
}

func (r row) isHeader() bool { return r.header != "" }

// groupedRows builds the rows for a model list. With no query it puts a
// Recent section first and then each configured provider; with a query it
// keeps the fuzzy matches, still grouped by provider.
func groupedRows(query string, withRecent bool, headerFor func(fxProvider) string) []row {
	var rows []row
	if query == "" && withRecent {
		rows = append(rows, row{header: "Recent"})
		for _, key := range fxRecent {
			if e, ok := fxFind(key); ok {
				rows = append(rows, row{e: e})
			}
		}
	}
	for _, p := range fxProviders() {
		if !p.configured() {
			continue
		}
		var match []row
		for _, m := range p.Models {
			e := fxEntry{P: p, M: m}
			if query == "" || fuzzy(m.Name+" "+m.ID+" "+p.Display, query) {
				match = append(match, row{e: e})
			}
		}
		if len(match) > 0 {
			rows = append(rows, row{header: headerFor(p)})
			rows = append(rows, match...)
		}
	}
	return rows
}

// selectable returns the indexes of the model rows.
func selectable(rows []row) []int {
	var out []int
	for i, r := range rows {
		if !r.isHeader() {
			out = append(out, i)
		}
	}
	return out
}

// startAt returns the cursor position of the current model, preferring its
// first appearance.
func startAt(rows []row) int {
	for n, i := range selectable(rows) {
		if rows[i].e.current() {
			return n
		}
	}
	return 0
}

// renderRows draws rows in a window of height lines around the cursor row.
// The header right above the first visible model row stays in view.
func renderRows(rows []row, cur, height int, draw func(r row, focused bool) string) string {
	sel := selectable(rows)
	if len(sel) == 0 {
		return ""
	}
	at := sel[min(cur, len(sel)-1)]
	top := 0
	if len(rows) > height {
		top = max(at-height/2, 0)
		top = min(top, len(rows)-height)
	}
	end := min(top+height, len(rows))
	lines := make([]string, 0, end-top)
	for i := top; i < end; i++ {
		lines = append(lines, draw(rows[i], i == at))
	}
	return strings.Join(lines, "\n")
}
