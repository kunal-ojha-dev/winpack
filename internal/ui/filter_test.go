package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"winpack/internal/pkgmgr"
)

func TestSubsequenceMatch(t *testing.T) {
	cases := []struct {
		pattern string
		s       string
		want    bool
	}{
		{pattern: "gg", s: "Git.Git", want: true},
		{pattern: "xyz", s: "Git.Git", want: false},
		{pattern: "", s: "anything", want: true},
		{pattern: "GIT", s: "git.git", want: true},
		{pattern: "vlc", s: "VLC media player", want: true},
		{pattern: "clv", s: "VLC media player", want: false},
	}

	for _, tc := range cases {
		if got := subsequenceMatch(tc.pattern, tc.s); got != tc.want {
			t.Errorf("subsequenceMatch(%q, %q) = %v, want %v", tc.pattern, tc.s, got, tc.want)
		}
	}
}

func modelWithFilterData(t *testing.T) Model {
	t.Helper()
	return apply(t, New(), InstalledMsg{Packages: []pkgmgr.Package{
		{Name: "Git", ID: "Git.Git", Version: "2.55.0", Source: "winget", Installed: true},
		{Name: "7-Zip", ID: "7zip.7zip", Version: "24.09", Source: "winget", Installed: true},
		{Name: "VLC", ID: "vlc", Version: "3.0.21", Source: "scoop", Installed: true},
	}})
}

func typeFilter(t *testing.T, m Model, text string) Model {
	t.Helper()
	for _, r := range text {
		m = apply(t, m, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return m
}

func TestFilterNarrowsRows(t *testing.T) {
	m := modelWithFilterData(t)
	if len(m.table.Rows()) != 3 {
		t.Fatalf("setup wants 3 rows, got %d", len(m.table.Rows()))
	}

	m = apply(t, m, tea.KeyPressMsg{Code: '/', Text: "/"})
	if !m.filterEditing {
		t.Fatal("/ did not open the filter input")
	}
	m = typeFilter(t, m, "gg")
	if len(m.table.Rows()) != 1 {
		t.Fatalf("filter should narrow to one row live, got %d: %v", len(m.table.Rows()), m.table.Rows())
	}
	m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})

	if m.filterEditing {
		t.Fatal("enter should leave filter editing")
	}
	if m.filterQuery != "gg" {
		t.Fatalf("filter query = %q, want gg", m.filterQuery)
	}
	rows := m.table.Rows()
	if len(rows) != 1 || rows[0][0] != "Git" {
		t.Fatalf("unexpected filtered rows: %v", rows)
	}
	pkg, ok := m.selected()
	if !ok || pkg.ID != "Git.Git" {
		t.Fatalf("selected package does not follow the filtered view: %+v ok=%v", pkg, ok)
	}
}

func TestSortCyclesColumns(t *testing.T) {
	packages := []pkgmgr.Package{
		{Name: "Zeta", ID: "zeta", Version: "1.0", Source: "winget", Installed: true},
		{Name: "Alpha", ID: "alpha", Version: "3.0", Source: "scoop", Installed: true},
		{Name: "Beta", ID: "beta", Version: "2.0", Source: "choco", Installed: true},
	}

	m := apply(t, New(), InstalledMsg{Packages: packages})
	if m.sortKey != SortName {
		t.Fatalf("default sort = %v, want SortName", m.sortKey)
	}
	wantOrder := func(step string, want ...string) {
		t.Helper()
		rows := m.table.Rows()
		if len(rows) != len(want) {
			t.Fatalf("%s: got %d rows, want %d", step, len(rows), len(want))
		}
		for i, name := range want {
			if rows[i][0] != name {
				t.Fatalf("%s: row %d = %q, want %q (%v)", step, i, rows[i][0], name, rows)
			}
		}
	}

	wantOrder("name", "Alpha", "Beta", "Zeta")

	m = apply(t, m, tea.KeyPressMsg{Code: 's', Text: "s"})
	if m.sortKey != SortVersion {
		t.Fatalf("after one s: sort = %v, want SortVersion", m.sortKey)
	}
	wantOrder("version", "Zeta", "Beta", "Alpha")

	m = apply(t, m, tea.KeyPressMsg{Code: 's', Text: "s"})
	if m.sortKey != SortSource {
		t.Fatalf("after two s: sort = %v, want SortSource", m.sortKey)
	}
	wantOrder("source", "Beta", "Alpha", "Zeta")

	m = apply(t, m, tea.KeyPressMsg{Code: 's', Text: "s"})
	if m.sortKey != SortName {
		t.Fatalf("sort should cycle back to SortName, got %v", m.sortKey)
	}
	wantOrder("name again", "Alpha", "Beta", "Zeta")
}

func TestFilterSurvivesRefresh(t *testing.T) {
	m := modelWithFilterData(t)
	m = apply(t, m, tea.KeyPressMsg{Code: '/', Text: "/"})
	m = typeFilter(t, m, "git")
	m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})

	// New data arrives carrying a non-matching package before the match.
	m = apply(t, m, InstalledMsg{Packages: []pkgmgr.Package{
		{Name: "VLC", ID: "vlc", Version: "3.0.21", Source: "scoop", Installed: true},
		{Name: "Git", ID: "Git.Git", Version: "2.56.1", Source: "winget", Installed: true},
		{Name: "7-Zip", ID: "7zip.7zip", Version: "24.09", Source: "winget", Installed: true},
	}})

	if m.filterQuery != "git" {
		t.Fatalf("filter query lost after refresh: %q", m.filterQuery)
	}
	rows := m.table.Rows()
	if len(rows) != 1 || rows[0][0] != "Git" {
		t.Fatalf("refresh should keep the active filter, got rows: %v", rows)
	}
}
