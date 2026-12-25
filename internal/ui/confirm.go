package ui

import (
	"strings"

	"winpack/internal/pkgmgr"
)

// confirmView renders the centered confirmation box for one operation.
func (m Model) confirmView(width int) string {
	if m.confirm == nil {
		return ""
	}

	contentWidth := modalContentWidth(width)
	codeWidth := max(contentWidth-2, 1)

	op := *m.confirm
	var b strings.Builder
	b.WriteString(modalTitleStyle().Render("Confirm " + op.Kind.String()))
	b.WriteString("\n\n")
	b.WriteString(renderWrappedPlain("Run this command?", contentWidth))
	b.WriteString("\n")
	b.WriteString(renderWrapped(codeBlockStyle(), op.Command(), codeWidth))
	b.WriteString("\n")
	if op.UseElevation {
		b.WriteString("\n")
		b.WriteString(renderWrapped(warningStyle(), "This will prompt for administrator rights (UAC).", contentWidth))
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(renderWrappedPlain("y / enter run    esc cancel", contentWidth))

	return modalBoxStyle().Render(b.String())
}

// summaryView renders the per-manager bulk upgrade outcome overlay.
func (m Model) summaryView(width int) string {
	contentWidth := modalContentWidth(width)
	var b strings.Builder
	b.WriteString(modalTitleStyle().Render("Bulk upgrade"))
	b.WriteString("\n\n")

	outcomes := make([]string, 0, len(m.summary))
	for _, outcome := range m.summary {
		switch {
		case outcome.Skipped:
			outcomes = append(outcomes, outcome.Manager+": skipped (not supported)")
		case outcome.Err != nil:
			outcomes = append(outcomes, outcome.Manager+": failed: "+outcome.Err.Error())
		default:
			outcomes = append(outcomes, outcome.Manager+": upgraded")
		}
	}
	if len(outcomes) > 0 {
		b.WriteString(renderWrappedPlain(strings.Join(outcomes, "\n"), contentWidth))
		b.WriteString("\n")
	}

	b.WriteString("\n")
	b.WriteString(renderWrappedPlain("enter / esc close", contentWidth))

	return modalBoxStyle().Render(b.String())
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
