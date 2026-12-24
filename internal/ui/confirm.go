package ui

import (
	"charm.land/lipgloss/v2"

	"winpack/internal/pkgmgr"
)

// confirmView renders the confirmation box for one operation.
func (m Model) confirmView() string {
	if m.confirm == nil {
		return ""
	}

	body := "Run this command?\n\n" + m.confirm.Command() + "\n\ny / enter run    esc cancel"

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		Padding(0, 1).
		Render(body)
}

// openConfirm stores op until the user accepts or dismisses it.
func (m *Model) openConfirm(op pkgmgr.Op) {
	m.confirm = &op
	m.status = "confirm " + op.Kind.String()
}

// closeConfirm dismisses the overlay without running anything.
func (m *Model) closeConfirm() {
	m.confirm = nil
	m.status = "operation cancelled"
}
