package ui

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

// layout budgets terminal height between the table and the log pane.
// Header, tab bar, status, and help take four fixed lines; the log gets 40% of
// the rest, capped at 12 rows, and the table gets the remainder.
func (m Model) layout(w, h int) (tableH, logH int) {
	_ = m
	_ = w

	const fixedLines = 4 // header, tab bar, status, help

	available := h - fixedLines
	if available < 1 {
		available = 1
	}

	logH = available * 40 / 100
	if logH > 12 {
		logH = 12
	}

	tableH = available - logH
	if tableH < 1 {
		tableH = 1
	}
	return tableH, logH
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
