package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestResizeSizesHiddenSearchAndFilterInputs(t *testing.T) {
	m := workspaceReadyModel(t, 120, 30)
	want := m.width - 4

	if got := m.search.Width(); got != want {
		t.Fatalf("search input width after resize on Installed = %d, want %d", got, want)
	}
	if got := m.filterInput.Width(); got != want {
		t.Fatalf("filter input width after resize = %d, want %d", got, want)
	}
}

func TestSearchInputKeepsFullQueryAfterTabSwitch(t *testing.T) {
	m := workspaceReadyModel(t, 80, 24)
	m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyTab})
	const query = "this-is-a-long-search-query"
	for _, r := range query {
		m = apply(t, m, tea.KeyPressMsg{Code: r, Text: string(r)})
	}

	lay := m.workspaceLayout()
	lines := strings.Split(stripANSI(m.View().Content), "\n")
	if !strings.Contains(lines[lay.Command.Y], query) {
		t.Fatalf("search input clipped after switching tabs:\n%s", lines[lay.Command.Y])
	}
}
