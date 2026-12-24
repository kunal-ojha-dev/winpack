package ui

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"winpack/internal/pkgmgr"
)

type fakeManager struct {
	name      string
	installed []pkgmgr.Package
	results   []pkgmgr.Package
	err       error
}

func (f fakeManager) Name() string { return f.name }
func (fakeManager) Detect(context.Context) (pkgmgr.Info, error) {
	return pkgmgr.Info{}, nil
}
func (f fakeManager) Installed(context.Context) ([]pkgmgr.Package, error) {
	return f.installed, f.err
}
func (f fakeManager) Search(context.Context, string) ([]pkgmgr.Package, error) {
	return f.results, f.err
}
func (fakeManager) Updates(context.Context) ([]pkgmgr.Package, error) { return nil, nil }
func (fakeManager) Install(context.Context, pkgmgr.Package, io.Writer) error {
	return nil
}
func (fakeManager) Uninstall(context.Context, pkgmgr.Package, io.Writer) error {
	return nil
}
func (fakeManager) Upgrade(context.Context, pkgmgr.Package, io.Writer) error {
	return nil
}

func TestManagersMsgStartsInstalledLoad(t *testing.T) {
	m := New()
	updated, cmd := m.Update(ManagersMsg{Detected: []pkgmgr.Detected{{
		Manager: fakeManager{name: "winget"},
	}}})
	m = updated.(Model)

	if cmd == nil {
		t.Fatal("detection should start the installed load")
	}
	if !m.loading {
		t.Fatal("the load should mark the model as loading")
	}
	if !strings.HasPrefix(m.status, "loading installed packages") {
		t.Fatalf("unexpected status: %q", m.status)
	}
}

func TestTabSwitchToUpdatesStartsLoad(t *testing.T) {
	m := New()
	m.managers = []pkgmgr.Manager{fakeManager{name: "winget"}}

	m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyTab})
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m = updated.(Model)

	if m.tab != TabUpdates {
		t.Fatalf("want Updates tab, got %v", m.tab)
	}
	if cmd == nil {
		t.Fatal("first visit to Updates should start a load")
	}
	if !m.loading {
		t.Fatal("the updates load should mark the model as loading")
	}
}

func TestInstalledMsgPopulatesTable(t *testing.T) {
	m := apply(t, New(), tea.WindowSizeMsg{Width: 100, Height: 30})
	m = apply(t, m, InstalledMsg{Packages: []pkgmgr.Package{
		{Name: "Git", ID: "Git.Git", Version: "2.55.0", Latest: "2.56.1", Source: "winget", Installed: true, Outdated: true},
		{Name: "7zip", ID: "7zip", Version: "24.09", Source: "choco", Installed: true},
	}})

	view := m.View().Content
	for _, want := range []string{"Git", "2.55.0", "2.56.1", "winget", "7zip", "choco"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view missing %q:\n%s", want, view)
		}
	}
}

func TestSearchRequiresQuery(t *testing.T) {
	m := New()
	m.managers = []pkgmgr.Manager{fakeManager{name: "winget"}}

	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m = updated.(Model)

	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)

	if cmd != nil {
		t.Fatal("an empty query must not run a command")
	}
	if !strings.Contains(m.View().Content, "query") {
		t.Fatalf("view should hint for a query:\n%s", m.View().Content)
	}
}

func TestNoManagersShowsGuidance(t *testing.T) {
	m := apply(t, New(), ManagersMsg{})

	view := m.View().Content
	for _, want := range []string{"No package managers", "winget", "choco", "scoop"} {
		if !strings.Contains(view, want) {
			t.Fatalf("guidance missing %q:\n%s", want, view)
		}
	}
}

func TestParserErrorKeepsPreviousRows(t *testing.T) {
	m := apply(t, New(), tea.WindowSizeMsg{Width: 100, Height: 30})
	m = apply(t, m, InstalledMsg{Packages: []pkgmgr.Package{
		{Name: "Git", ID: "Git.Git", Version: "2.55.0", Source: "winget", Installed: true},
	}})
	m = apply(t, m, InstalledMsg{Errs: []error{errors.New("choco: line 2: bad row")}})

	view := m.View().Content
	if !strings.Contains(view, "Git") {
		t.Fatalf("previous rows were dropped:\n%s", view)
	}
	if !strings.Contains(view, "bad row") {
		t.Fatalf("error banner missing:\n%s", view)
	}
}

func TestTabSwitchPreservesFilter(t *testing.T) {
	m := New()

	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m = updated.(Model)
	if m.tab != TabSearch {
		t.Fatalf("want Search tab, got %v", m.tab)
	}
	m.search.SetValue("git")

	for i := 0; i < 3; i++ {
		updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
		m = updated.(Model)
	}

	if m.tab != TabSearch {
		t.Fatalf("want to return to Search tab, got %v", m.tab)
	}
	if got := m.search.Value(); got != "git" {
		t.Fatalf("query was lost on tab switch: %q", got)
	}
}

func TestLoadInstalledCmdCollectsRowsAndErrors(t *testing.T) {
	cmd := loadInstalledCmd(context.Background(), []pkgmgr.Manager{
		fakeManager{name: "winget", installed: []pkgmgr.Package{{Name: "Git", Source: "winget"}}},
		fakeManager{name: "choco", err: errors.New("boom")},
	}, 0)

	msg, ok := cmd().(InstalledMsg)
	if !ok {
		t.Fatalf("want InstalledMsg, got %T", cmd())
	}
	if len(msg.Packages) != 1 || msg.Packages[0].Name != "Git" {
		t.Fatalf("unexpected packages: %+v", msg.Packages)
	}
	if len(msg.Errs) != 1 || !strings.Contains(msg.Errs[0].Error(), "choco") {
		t.Fatalf("unexpected errors: %v", msg.Errs)
	}
}
