package ui

import (
	tea "charm.land/bubbletea/v2"
)

// helpOverlay renders the full keymap in a bordered modal box.
func (m Model) helpOverlay(width int) string {
	h := m.help
	h.SetWidth(modalContentWidth(width))
	body := modalTitleStyle().Render("Keyboard shortcuts") + "\n\n" +
		h.FullHelpView(m.keys.FullHelp()) +
		"\n\n" + renderWrappedPlain("? / esc close", modalContentWidth(width))

	return modalBoxStyle().Render(body)
}

// toggleHelp opens or closes the help overlay.
func (m Model) toggleHelp() (tea.Model, tea.Cmd) {
	m.showHelp = !m.showHelp
	if m.showHelp {
		m.status = "keyboard shortcuts"
	}
	return m, nil
}
