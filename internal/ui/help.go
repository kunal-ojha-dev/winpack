package ui

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// helpOverlay renders the full keymap in a bordered box.
func (m Model) helpOverlay() string {
	body := "Keyboard shortcuts\n\n" + m.help.FullHelpView(m.keys.FullHelp()) +
		"\n\n? / esc close"

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		Padding(0, 1).
		Render(body)
}

// toggleHelp opens or closes the help overlay.
func (m Model) toggleHelp() (tea.Model, tea.Cmd) {
	m.showHelp = !m.showHelp
	if m.showHelp {
		m.status = "keyboard shortcuts"
	}
	return m, nil
}
