package ui

// Settings carries the UI preferences persisted across launches.
type Settings struct {
	Tab      int
	SortKey  int
	Filter   string
	ShowHelp bool
}

// Settings returns the model's current persistable preferences.
func (m Model) Settings() Settings {
	return Settings{
		Tab:      int(m.tab),
		SortKey:  int(m.sortKey),
		Filter:   m.filterQuery,
		ShowHelp: m.showHelp,
	}
}

// ApplySettings restores persisted preferences, clamping out-of-range tab and
// sort values back to safe defaults.
func (m *Model) ApplySettings(s Settings) {
	tab := Tab(s.Tab)
	if tab < TabInstalled || tab > TabUpdates {
		tab = TabInstalled
	}
	m.tab = tab

	key := SortKey(s.SortKey)
	if key < SortName || key > SortSource {
		key = SortName
	}
	m.sortKey = key

	m.filterQuery = s.Filter
	m.filterInput.SetValue(s.Filter)
	m.showHelp = s.ShowHelp
	m.refreshTable()
}
