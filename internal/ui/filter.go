package ui

import (
	"sort"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"winpack/internal/pkgmgr"
)

// SortKey selects the column used to order table rows.
type SortKey int

const (
	// SortName orders packages by display name.
	SortName SortKey = iota
	// SortVersion orders packages by their installed version.
	SortVersion
	// SortSource orders packages by package manager.
	SortSource
)

// next returns the next sort key in the cycle.
func (k SortKey) next() SortKey {
	return (k + 1) % 3
}

// label returns the sort key's display name.
func (k SortKey) label() string {
	switch k {
	case SortVersion:
		return "version"
	case SortSource:
		return "source"
	default:
		return "name"
	}
}

// newFilter builds the live filter input. The placeholder doubles as the
// instruction while the input is focused.
func newFilter() textinput.Model {
	input := textinput.New()
	input.Prompt = "filter: "
	input.Placeholder = "type to filter, enter apply, esc cancel"
	input.CharLimit = 64
	input.SetStyles(inputStyles())

	return input
}

// subsequenceMatch reports whether pattern is a case-insensitive subsequence of s.
func subsequenceMatch(pattern, s string) bool {
	if pattern == "" {
		return true
	}

	needle := []rune(strings.ToLower(pattern))
	at := 0
	for _, r := range strings.ToLower(s) {
		if r == needle[at] {
			at++
			if at == len(needle) {
				return true
			}
		}
	}
	return false
}

// activeFilter returns the query currently applied to the table, including
// live edits before the filter input is committed.
func (m Model) activeFilter() string {
	if m.filterEditing {
		return strings.TrimSpace(m.filterInput.Value())
	}
	return m.filterQuery
}

// displayedPackages returns the active tab's package list after filtering and
// sorting. It never mutates the stored slices.
func (m Model) displayedPackages() []pkgmgr.Package {
	pkgs := m.visiblePackages()
	pattern := m.activeFilter()

	out := make([]pkgmgr.Package, 0, len(pkgs))
	for _, pkg := range pkgs {
		if pattern != "" &&
			!subsequenceMatch(pattern, pkg.Name) &&
			!subsequenceMatch(pattern, pkg.ID) &&
			!subsequenceMatch(pattern, pkg.Source) {
			continue
		}
		out = append(out, pkg)
	}

	sort.SliceStable(out, func(i, j int) bool {
		return lessBySortKey(m.sortKey, out[i], out[j])
	})
	return out
}

// lessBySortKey compares two packages for the active sort column, using name,
// source, version, and id as deterministic tie-breakers.
func lessBySortKey(key SortKey, a, b pkgmgr.Package) bool {
	switch key {
	case SortVersion:
		if c := compareFold(a.Version, b.Version); c != 0 {
			return c < 0
		}
	case SortSource:
		if c := compareFold(a.Source, b.Source); c != 0 {
			return c < 0
		}
	}

	if c := compareFold(a.Name, b.Name); c != 0 {
		return c < 0
	}
	if c := compareFold(a.Source, b.Source); c != 0 {
		return c < 0
	}
	if c := compareFold(a.Version, b.Version); c != 0 {
		return c < 0
	}
	return a.ID < b.ID
}

func compareFold(a, b string) int {
	return strings.Compare(strings.ToLower(a), strings.ToLower(b))
}

// startFilter opens the filter input prefilled with the committed query.
func (m Model) startFilter() (tea.Model, tea.Cmd) {
	m.filterEditing = true
	m.filterInput.SetValue(m.filterQuery)
	m.filterInput.CursorEnd()
	m.search.Blur()
	m.table.Blur()

	return m, m.filterInput.Focus()
}

// cycleSort advances Name -> Version -> Source -> Name and re-renders rows.
func (m Model) cycleSort() (tea.Model, tea.Cmd) {
	m.sortKey = m.sortKey.next()
	m.refreshTable()
	m.status = "sorted by " + m.sortKey.label()

	return m, nil
}
