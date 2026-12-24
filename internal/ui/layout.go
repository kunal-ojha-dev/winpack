package ui

import "strings"

// State identifies what the main body should render.
type State int

const (
	// StateLoading means a fetch is in flight and there are no rows yet.
	StateLoading State = iota
	// StateEmpty means the fetch finished with no matching rows.
	StateEmpty
	// StateError means the fetch failed and there are no rows to keep.
	StateError
	// StateReady means rows are available to show.
	StateReady
)

const (
	// fixedChromeLines is header, tab bar, status, and help.
	fixedChromeLines = 4
	// minLogTerminalHeight is the shortest terminal that still shows the log
	// pane. Below it the space belongs to the table instead.
	minLogTerminalHeight = 16
	maxLogHeight         = 12
)

// layout budgets terminal height between the table and the log pane. Fixed
// chrome (header, tab bar, status, help) plus state-specific lines (search
// input, filter line, error banners) are subtracted first; the log gets 40% of
// the rest, capped at 12 rows, and the table gets the remainder. Short
// terminals omit the log pane so the table has room.
func (m Model) layout(w, h int) (tableH, logH int) {
	_ = w

	available := h - fixedChromeLines - m.chromeLines()
	if available < 1 {
		available = 1
	}

	if h >= minLogTerminalHeight {
		logH = available * 40 / 100
		if logH > maxLogHeight {
			logH = maxLogHeight
		}
	}

	tableH = available - logH
	if tableH < 1 {
		tableH = 1
	}
	return tableH, logH
}

// chromeLines counts the lines View adds above or below the table beyond the
// four fixed chrome lines: the active overlay or guidance, the search input,
// the filter line, and error banners.
func (m Model) chromeLines() int {
	lines := 0

	switch {
	case m.confirm != nil:
		lines += countLines(m.confirmView())
	case m.showSummary:
		lines += countLines(m.summaryView())
	case m.showHelp:
		lines += countLines(m.helpOverlay())
	case m.showGuidance():
		if m.detected {
			lines += countLines(guidance)
		} else {
			lines++
		}
	default:
		if m.tab == TabSearch {
			lines++
		}
		if m.filterEditing || m.filterQuery != "" {
			lines++
		}
	}

	lines += len(m.errs)
	if m.err != nil {
		lines++
	}
	return lines
}

// countLines reports how many rendered lines s occupies.
func countLines(s string) int {
	if s == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}

// clipLines trims rendered content to max lines so tiny terminals never scroll
// or overflow, regardless of overlays, errors, or wrapped content.
func clipLines(content string, limit int) string {
	if limit < 1 {
		limit = 1
	}
	lines := strings.Split(content, "\n")
	if len(lines) <= limit {
		return content
	}
	return strings.Join(lines[:limit], "\n")
}

// state classifies the current view for explicit loading/empty/error/ready
// rendering. Existing rows always win so a failed refresh keeps them visible.
func (m Model) state() State {
	if len(m.displayedPackages()) > 0 {
		return StateReady
	}
	if m.loading {
		return StateLoading
	}
	if len(m.errs) > 0 || m.err != nil {
		return StateError
	}
	return StateEmpty
}

// loadingMessage names the in-flight work for the active tab.
func (m Model) loadingMessage() string {
	switch m.tab {
	case TabSearch:
		return "Searching…"
	case TabUpdates:
		return "checking for updates…"
	default:
		return "Loading installed packages…"
	}
}
