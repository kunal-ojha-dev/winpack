package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"winpack/internal/pkgmgr"
)

func TestNewLoggerWritesSessionLog(t *testing.T) {
	base := t.TempDir()
	t.Setenv("LOCALAPPDATA", base)

	f, err := NewLogger()
	if err != nil {
		t.Fatalf("new logger: %v", err)
	}

	wantDir := filepath.Join(base, "winpack", "logs")
	if got := filepath.Dir(f.Name()); got != wantDir {
		t.Fatalf("log dir = %q, want %q", got, wantDir)
	}
	wantName := "winpack-" + time.Now().Format("2006-01-02") + ".log"
	if got := filepath.Base(f.Name()); got != wantName {
		t.Fatalf("log name = %q, want %q", got, wantName)
	}

	m := New()
	m.SetLogger(f)
	m = apply(t, m, LineMsg{Source: "winget", Text: "installing Git.Git"})

	if err := f.Close(); err != nil {
		t.Fatalf("close log: %v", err)
	}
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if !strings.Contains(string(data), "installing Git.Git") {
		t.Fatalf("session log missing command output: %q", data)
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	m := New()
	m = apply(t, m, InstalledMsg{Packages: []pkgmgr.Package{
		{Name: "Git", ID: "Git.Git", Source: "winget", Installed: true},
		{Name: "7-Zip", ID: "7zip.7zip", Source: "winget", Installed: true},
	}})

	m.ApplySettings(Settings{
		Tab:      int(TabUpdates),
		SortKey:  int(SortVersion),
		Filter:   "gg",
		ShowHelp: true,
	})

	got := m.Settings()
	if got.Tab != int(TabUpdates) || got.SortKey != int(SortVersion) ||
		got.Filter != "gg" || !got.ShowHelp {
		t.Fatalf("settings round trip = %+v", got)
	}
	if !strings.Contains(m.View().Content, "Keyboard shortcuts") {
		t.Fatalf("restored show-help setting did not open the overlay:\n%s", m.View().Content)
	}
	if m.tab != TabUpdates || m.sortKey != SortVersion || m.filterQuery != "gg" {
		t.Fatalf("settings not applied to model: tab=%v sort=%v filter=%q", m.tab, m.sortKey, m.filterQuery)
	}

	// Invalid persisted values clamp to safe defaults.
	m.ApplySettings(Settings{Tab: 99, SortKey: -4, Filter: "", ShowHelp: false})
	got = m.Settings()
	if got.Tab != int(TabInstalled) || got.SortKey != int(SortName) || got.ShowHelp {
		t.Fatalf("invalid settings not clamped: %+v", got)
	}
	m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyTab})
	if m.tab != TabSearch {
		t.Fatalf("clamped tab should start at Installed, got %v", m.tab)
	}
}
