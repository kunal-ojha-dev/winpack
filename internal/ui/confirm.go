package ui

import (
	"strings"

	"charm.land/lipgloss/v2"

	"winpack/internal/pkgmgr"
)

// confirmView renders the confirmation box for one operation.
func (m Model) confirmView() string {
	if m.confirm == nil {
		return ""
	}

	body := "Run this command?\n\n" + m.confirm.Command() + "\n"
	if m.confirm.UseElevation {
		body += "\nThis will prompt for administrator rights (UAC).\n"
	}
	body += "\ny / enter run    esc cancel"

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		Padding(0, 1).
		Render(body)
}

// summaryView renders the per-manager bulk upgrade outcome overlay.
func (m Model) summaryView() string {
	var b strings.Builder
	b.WriteString("Bulk upgrade\n\n")

	for _, outcome := range m.summary {
		switch {
		case outcome.Skipped:
			b.WriteString(outcome.Manager + ": skipped (not supported)\n")
		case outcome.Err != nil:
			b.WriteString(outcome.Manager + ": failed: " + outcome.Err.Error() + "\n")
		default:
			b.WriteString(outcome.Manager + ": upgraded\n")
		}
	}

	b.WriteString("\nenter / esc close")

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		Padding(0, 1).
		Render(b.String())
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
