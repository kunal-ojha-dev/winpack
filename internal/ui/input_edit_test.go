package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"winpack/internal/pkgmgr"
)

func TestSearchTableEnterReopensQueryEditing(t *testing.T) {
	m := New()
	m.managers = []pkgmgr.Manager{fakeManager{name: "winget"}}
	m = apply(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyTab})
	m.search.SetValue("git")
	m.search.SetCursor(0)

	// Enter in the focused query starts the search and hands focus to results.
	m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.search.Focused() || !m.table.Focused() {
		t.Fatalf("after running a search: search.focused=%v table.focused=%v", m.search.Focused(), m.table.Focused())
	}
	gen := m.loadGen

	// A committed filter exists, but Enter on Search results edits the query.
	m.filterQuery = "gg"
	m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})

	if !m.search.Focused() {
		t.Fatal("enter on search results should focus the query input")
	}
	if m.table.Focused() {
		t.Fatal("enter on search results should blur the table")
	}
	if m.filterEditing {
		t.Fatal("enter on search results must not open the filter input")
	}
	if got := m.search.Position(); got != len("git") {
		t.Fatalf("search cursor position = %d, want end at %d", got, len("git"))
	}
	if m.loadGen != gen {
		t.Fatalf("enter on search results started a new search (gen %d -> %d)", gen, m.loadGen)
	}

	m = apply(t, m, tea.KeyPressMsg{Code: 'x', Text: "x"})
	if got := m.search.Value(); got != "gitx" {
		t.Fatalf("typing after enter produced query %q, want gitx", got)
	}
}

func TestFilterReopensWithSlashAndEnter(t *testing.T) {
	for _, tc := range []struct {
		name string
		tab  Tab
	}{
		{name: "installed", tab: TabInstalled},
		{name: "updates", tab: TabUpdates},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := modelWithFilterData(t)
			m.tab = tc.tab
			if tc.tab == TabUpdates {
				m.updates = m.packages
			}
			m.refreshTable()

			m = apply(t, m, tea.KeyPressMsg{Code: '/', Text: "/"})
			m = typeFilter(t, m, "gg")
			m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
			if m.filterEditing || m.filterQuery != "gg" {
				t.Fatalf("filter did not commit: editing=%v query=%q", m.filterEditing, m.filterQuery)
			}
			if !m.table.Focused() || m.filterInput.Focused() || m.search.Focused() {
				t.Fatalf("focus after filter commit: table=%v filter=%v search=%v",
					m.table.Focused(), m.filterInput.Focused(), m.search.Focused())
			}

			// Slash reopens the committed filter prefilled with the cursor at the end.
			m = apply(t, m, tea.KeyPressMsg{Code: '/', Text: "/"})
			if !m.filterEditing || !m.filterInput.Focused() {
				t.Fatal("/ did not reopen the committed filter")
			}
			if m.table.Focused() || m.search.Focused() {
				t.Fatal("filter editing must own focus exclusively")
			}
			if got := m.filterInput.Value(); got != "gg" {
				t.Fatalf("reopened filter value = %q, want gg", got)
			}
			if got := m.filterInput.Position(); got != len("gg") {
				t.Fatalf("reopened filter cursor = %d, want end at %d", got, len("gg"))
			}
			m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
			if m.filterEditing || m.filterQuery != "gg" || !m.table.Focused() {
				t.Fatalf("cancelling filter edit changed state: editing=%v query=%q table=%v",
					m.filterEditing, m.filterQuery, m.table.Focused())
			}

			// Enter on the table reopens the committed filter too.
			m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
			if !m.filterEditing || !m.filterInput.Focused() {
				t.Fatal("enter did not reopen the committed filter")
			}
			if got := m.filterInput.Value(); got != "gg" {
				t.Fatalf("enter-reopened filter value = %q, want gg", got)
			}
			if got := m.filterInput.Position(); got != len("gg") {
				t.Fatalf("enter-reopened filter cursor = %d, want end at %d", got, len("gg"))
			}
			m = typeFilter(t, m, "x")
			if got := m.filterInput.Value(); got != "ggx" {
				t.Fatalf("typing after reopen produced filter %q, want ggx", got)
			}
			m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
			if m.filterEditing || m.filterQuery != "gg" {
				t.Fatalf("escape should restore committed filter: editing=%v query=%q", m.filterEditing, m.filterQuery)
			}
		})
	}
}

func TestEnterWithoutCommittedFilterIsNotFilterEdit(t *testing.T) {
	m := modelWithFilterData(t)
	m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.filterEditing {
		t.Fatal("enter with no committed filter must not open the filter input")
	}
}

func TestFooterAndFilterSummaryAdvertiseEditing(t *testing.T) {
	m := workspaceReadyModel(t, 120, 30)
	m = apply(t, m, tea.KeyPressMsg{Code: '/', Text: "/"})
	m = typeFilter(t, m, "gg")
	m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})

	footer := stripANSI(lastLine(m.View().Content))
	if !strings.Contains(footer, "enter edit filter") {
		t.Fatalf("committed filter footer missing edit hint:\n%s", footer)
	}
	strip := stripANSI(m.commandStrip(80))
	if !strings.Contains(strip, "/ edit") {
		t.Fatalf("committed filter summary missing edit hint: %q", strip)
	}

	search := workspaceReadyModel(t, 120, 30)
	search = apply(t, search, tea.KeyPressMsg{Code: tea.KeyTab})
	search.search.SetValue("git")
	search = apply(t, search, tea.KeyPressMsg{Code: tea.KeyEnter})
	searchFooter := stripANSI(lastLine(search.View().Content))
	if !strings.Contains(searchFooter, "enter edit query") {
		t.Fatalf("search table footer missing edit query hint:\n%s", searchFooter)
	}
}
