package ui

import (
	"fmt"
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
		case outcome.Cancelled:
			outcomes = append(outcomes, outcome.Manager+": cancelled")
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

// hasActiveWork reports whether anything will need to be cancelled or waited
// for before exiting.
func (m Model) hasActiveWork() bool {
	return m.running || m.loading || len(m.searching) > 0 || len(m.queue) > 0 || m.hasTrackedWork()
}

// exitView renders the exit confirmation, or the non-dismissible cancelling
// state while tracked work stops.
func (m Model) exitView(width int) string {
	contentWidth := modalContentWidth(width)
	var b strings.Builder

	if m.exiting {
		b.WriteString(modalTitleStyle().Render("Cancelling work…"))
		b.WriteString("\n\n")
		b.WriteString(renderWrappedPlain(
			"Waiting for running operations, searches, and elevated helpers to stop before exiting.",
			contentWidth,
		))
		return modalBoxStyle().Render(b.String())
	}

	b.WriteString(modalTitleStyle().Render("Quit winpack?"))
	b.WriteString("\n\n")
	if m.hasActiveWork() {
		lines := []string{"Work is still running and will be cancelled before exit."}
		if len(m.queue) > 0 {
			lines = append(lines, fmt.Sprintf("%d queued operation(s) will be discarded.", len(m.queue)))
		}
		if m.elevatedActive {
			lines = append(lines, "An active elevated Chocolatey helper will be cancelled and waited for. Dismiss any UAC prompt if one is open.")
		}
		b.WriteString(renderWrapped(warningStyle(), strings.Join(lines, "\n\n"), contentWidth))
		b.WriteString("\n\n")
	}
	b.WriteString(renderWrappedPlain("y / enter quit    esc / n cancel", contentWidth))

	return modalBoxStyle().Render(b.String())
}

// bulkConfirmView lists managers in execution order and warns that bulk
// upgrades are unattended and may prompt for UAC.
func (m Model) bulkConfirmView(width int) string {
	contentWidth := modalContentWidth(width)
	var b strings.Builder
	b.WriteString(modalTitleStyle().Render("Upgrade all packages"))
	b.WriteString("\n\n")
	b.WriteString(renderWrappedPlain("Bulk upgrade runs managers in this order:", contentWidth))
	b.WriteString("\n")
	for _, manager := range m.managers {
		line := "  • " + manager.Name()
		if _, ok := manager.(pkgmgr.BulkUpgrader); !ok {
			line += " (skipped: not supported)"
		}
		b.WriteString(renderWrappedPlain(line, contentWidth))
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(renderWrapped(warningStyle(),
		"Bulk upgrade runs unattended manager commands. Chocolatey may prompt for administrator rights (UAC).",
		contentWidth))
	b.WriteString("\n\n")
	b.WriteString(renderWrappedPlain("y / enter upgrade all    esc / n cancel", contentWidth))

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
