package ui

import (
	"charm.land/bubbles/v2/table"

	"winpack/internal/pkgmgr"
)

// tableFocusStyle keeps the selected row visible without repainting the whole
// screen. The default bubble styles are already readable in Windows Terminal.
func newTable() table.Model {
	t := table.New(
		table.WithColumns(tableColumns(80)),
		table.WithFocused(true),
		table.WithHeight(10),
		table.WithWidth(80),
		table.WithStyles(tableStyles()),
	)
	return t
}

// tableColumns sizes Name, Version, Latest, and Source for the given terminal
// width. Each column loses two cells to the default cell padding.
func tableColumns(width int) []table.Column {
	if width < 1 {
		width = 1
	}

	inner := width - 8
	if inner < 4 {
		inner = 4
	}

	name := inner * 42 / 100
	version := inner * 20 / 100
	latest := inner * 20 / 100
	source := inner - name - version - latest

	for _, w := range []*int{&name, &version, &latest, &source} {
		if *w < 3 {
			*w = 3
		}
	}

	return []table.Column{
		{Title: "Name", Width: name},
		{Title: "Version", Width: version},
		{Title: "Latest", Width: latest},
		{Title: "Source", Width: source},
	}
}

// refreshTable rebuilds the rows for the active tab. It is the only place
// that writes table rows, so tab switches and data messages cannot drift.
func (m *Model) refreshTable() {
	pkgs := m.displayedPackages()
	rows := make([]table.Row, 0, len(pkgs))

	for _, pkg := range pkgs {
		rows = append(rows, table.Row{
			displayName(pkg),
			orDash(pkg.Version),
			orDash(pkg.Latest),
			sourceLabel(pkg),
		})
	}

	m.table.SetRows(rows)
}

// visiblePackages returns the data backing the active tab.
func (m Model) visiblePackages() []pkgmgr.Package {
	switch m.tab {
	case TabSearch:
		return m.results
	case TabUpdates:
		return m.updates
	default:
		return m.packages
	}
}

// selected returns the package under the cursor, if any.
func (m Model) selected() (pkgmgr.Package, bool) {
	pkgs := m.displayedPackages()
	cursor := m.table.Cursor()
	if cursor < 0 || cursor >= len(pkgs) {
		return pkgmgr.Package{}, false
	}
	return pkgs[cursor], true
}

// displayName appends an ellipsis when the manager shortened the name, so the
// row does not silently pretend to be complete.
func displayName(pkg pkgmgr.Package) string {
	if pkg.Truncated {
		return pkg.Name + "…"
	}
	return pkg.Name
}

// sourceLabel marks outdated rows so the Installed and Updates tabs both show
// which packages can move to Latest.
func sourceLabel(pkg pkgmgr.Package) string {
	if pkg.Outdated {
		return pkg.Source + " ↑"
	}
	return pkg.Source
}

// orDash renders an unknown value without leaving a blank gap.
func orDash(value string) string {
	if value == "" {
		return "-"
	}
	return value
}
