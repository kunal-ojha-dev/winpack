package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"winpack/internal/pkgmgr"
	"winpack/internal/pkgmgr/winget"
)

func modelWithInstalled(t *testing.T) Model {
	t.Helper()

	m := New()
	m.managers = []pkgmgr.Manager{winget.New()}
	return apply(t, m, InstalledMsg{Packages: []pkgmgr.Package{{
		Name:      "Git",
		ID:        "Git.Git",
		Version:   "2.55.0",
		Latest:    "2.56.1",
		Source:    "winget",
		Installed: true,
		Outdated:  true,
	}}})
}

func TestInstallKeyOpensConfirmation(t *testing.T) {
	m := modelWithInstalled(t)

	updated, _ := m.Update(tea.KeyPressMsg{Code: 'i', Text: "i"})
	m = updated.(Model)

	if m.confirm == nil {
		t.Fatal("i did not open the confirmation overlay")
	}
	if m.confirm.Kind != pkgmgr.OpInstall {
		t.Fatalf("want install op, got %v", m.confirm.Kind)
	}

	view := m.View().Content
	for _, want := range []string{
		"winget install --id Git.Git -e --source winget",
		"--accept-package-agreements",
		"--disable-interactivity",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("confirmation missing %q:\n%s", want, view)
		}
	}
}

func TestUninstallAndUpgradeKeysOpenConfirmation(t *testing.T) {
	cases := []struct {
		key  rune
		kind pkgmgr.OpKind
		want string
	}{
		{key: 'x', kind: pkgmgr.OpUninstall, want: "winget uninstall --id Git.Git"},
		{key: 'u', kind: pkgmgr.OpUpgrade, want: "winget upgrade --id Git.Git"},
	}

	for _, tc := range cases {
		m := modelWithInstalled(t)
		updated, _ := m.Update(tea.KeyPressMsg{Code: tc.key, Text: string(tc.key)})
		m = updated.(Model)

		if m.confirm == nil || m.confirm.Kind != tc.kind {
			t.Fatalf("%c did not open a %s confirmation", tc.key, tc.kind)
		}
		if !strings.Contains(m.View().Content, tc.want) {
			t.Fatalf("%c overlay missing %q:\n%s", tc.key, tc.want, m.View().Content)
		}
	}
}

func TestOpKeysRequireSelection(t *testing.T) {
	m := New()
	m.managers = []pkgmgr.Manager{winget.New()}

	updated, _ := m.Update(tea.KeyPressMsg{Code: 'i', Text: "i"})
	m = updated.(Model)

	if m.confirm != nil {
		t.Fatal("no package is selected; nothing should be confirmed")
	}
	if m.status != "select a package first" {
		t.Fatalf("unexpected status: %q", m.status)
	}
}

func TestUninstallRejectsUninstalledSearchResult(t *testing.T) {
	m := New()
	m.managers = []pkgmgr.Manager{winget.New()}
	m = apply(t, m, SearchManagerMsg{
		Manager: "winget",
		Query:   "git",
		Packages: []pkgmgr.Package{{
			Name: "Git", ID: "Git.Git", Source: "winget",
		}},
	})
	m.tab = TabSearch
	m.refreshTable()

	updated, _ := m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	m = updated.(Model)

	if m.confirm != nil {
		t.Fatal("an uninstalled search result cannot be uninstalled")
	}
	if m.status != "select an installed package" {
		t.Fatalf("unexpected status: %q", m.status)
	}
}

func TestSearchEnterMovesFocusToResultsAndInstallWorks(t *testing.T) {
	m := New()
	m.managers = []pkgmgr.Manager{winget.New()}
	m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyTab})
	m.search.SetValue("7zip")

	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)

	if cmd == nil {
		t.Fatal("enter with a query should start a search")
	}
	if m.search.Focused() {
		t.Fatal("after starting a search the input should blur so results are actionable")
	}
	if !m.table.Focused() {
		t.Fatal("the table should receive focus after a search starts")
	}

	m = apply(t, m, SearchManagerMsg{
		Manager: "winget",
		Query:   "7zip",
		Packages: []pkgmgr.Package{{
			Name: "7-Zip", ID: "7zip.7zip", Version: "26.06", Source: "winget",
		}},
	})

	updated, _ = m.Update(tea.KeyPressMsg{Code: 'i', Text: "i"})
	m = updated.(Model)

	if m.confirm == nil || m.confirm.Kind != pkgmgr.OpInstall {
		t.Fatal("i on a search result should open an install confirmation")
	}
}

func TestOpDoneRefreshesInstalledList(t *testing.T) {
	m := modelWithInstalled(t)
	op := pkgmgr.Op{
		Kind:    pkgmgr.OpInstall,
		Manager: m.managers[0],
		Package: pkgmgr.Package{ID: "Git.Git", Source: "winget"},
	}

	updated, cmd := m.Update(OpDoneMsg{Op: op})
	m = updated.(Model)

	if cmd == nil {
		t.Fatal("a finished operation should request a refresh")
	}
	if !m.loading {
		t.Fatal("the refresh should mark the model as loading")
	}
}
