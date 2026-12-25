package ui

import "strings"

// validTab reports whether tab is one of the rendered tabs.
func validTab(tab Tab) bool {
	return tab >= TabInstalled && tab <= TabUpdates
}

// setTabErrors replaces the load errors recorded for tab. A copy is stored so
// later mutations of the caller's slice cannot change what is displayed.
func (m *Model) setTabErrors(tab Tab, errs []error) {
	if !validTab(tab) {
		return
	}
	m.loadErrs[tab] = append([]error(nil), errs...)
}

// clearTabErrors drops the load errors recorded for tab, such as when a new
// load replaces the previous result.
func (m *Model) clearTabErrors(tab Tab) {
	if !validTab(tab) {
		return
	}
	m.loadErrs[tab] = nil
}

// tabErrors returns the load errors belonging to the active tab only. Errors
// from another tab's load must not leak onto the current screen.
func (m Model) tabErrors() []error {
	if !validTab(m.tab) {
		return nil
	}
	return m.loadErrs[m.tab]
}

// activeErrors returns the active tab's load errors plus any pending
// operation error. Operation errors are cleared on the next user action.
func (m Model) activeErrors() []error {
	errs := append([]error(nil), m.tabErrors()...)
	if m.err != nil {
		errs = append(errs, m.err)
	}
	return errs
}

// noticeText renders the active notices as one plain line. It returns an
// empty string when there is nothing to report.
func (m Model) noticeText() string {
	errs := m.activeErrors()
	if len(errs) == 0 {
		return ""
	}

	parts := make([]string, 0, len(errs))
	for _, err := range errs {
		parts = append(parts, strings.Join(strings.Fields(err.Error()), " "))
	}
	return "! " + strings.Join(parts, "   ")
}
