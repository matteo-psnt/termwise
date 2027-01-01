package agentui

import tea "charm.land/bubbletea/v2"

// slashPickerMode is active while a slash-command sub-picker (e.g. /effort,
// /theme, /model) is open. Selection runs the corresponding command.
type slashPickerMode struct{}

func (slashPickerMode) handleKey(m Model, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.slashPicker == nil {
		m.state = stateIdle
		return m, nil
	}
	before := m.slashPicker.focused()
	updated, res := m.slashPicker.Update(msg)
	m.slashPicker = &updated
	cmd := findSlashCommand(updated.cmd)
	switch {
	case res.cancelled, res.submitted, res.session:
		m.slashPicker = nil
		m.state = stateIdle
		// Undo the preview even for a pick: if the command fails, what was in
		// use before it still is.
		if cmd != nil && cmd.Preview != nil {
			m = cmd.Preview(m, updated.current)
			m.refreshViewport()
		}
		if cmd == nil || res.cancelled {
			return m, nil
		}
		if res.session && cmd.Session != nil {
			return cmd.Session(m, res.value)
		}
		return cmd.Run(m, []string{res.value})
	}
	return m.previewFocused(before), nil
}

// previewFocused tries out the picker's row when it is not the one focused
// before.
func (m Model) previewFocused(before string) Model {
	cmd := findSlashCommand(m.slashPicker.cmd)
	if after := m.slashPicker.focused(); after != before && after != "" && cmd != nil && cmd.Preview != nil {
		m = cmd.Preview(m, after)
		m.refreshViewport()
	}
	return m
}

func (slashPickerMode) renderInputRow(m Model, _ int) string {
	if m.slashPicker == nil {
		return ""
	}
	return m.slashPicker.View(m.renderer)
}

// helpBindings preserves the pre-refactor behavior: picker screens fall through
// to the idle bindings. The picker's own controls are shown inline in its view.
func (slashPickerMode) helpBindings(m Model) []binding {
	return idleMode{}.helpBindings(m)
}
