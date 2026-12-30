package ui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"winpack/internal/pkgmgr"
)

func readyModel(t *testing.T) Model {
	t.Helper()

	m := apply(t, New(), tea.WindowSizeMsg{Width: 100, Height: 30})
	m.managers = []pkgmgr.Manager{taggedManager{name: "winget"}}
	return apply(t, m, InstalledMsg{Packages: []pkgmgr.Package{{
		Name: "Git", ID: "Git.Git", Version: "2.55.0", Source: "winget", Installed: true,
	}}})
}

func TestLoadErrorsAreScopedToTheirTab(t *testing.T) {
	m := readyModel(t)

	m = apply(t, m, SearchManagerMsg{
		Manager: "winget",
		Query:   "git",
		Err:     errors.New("searchboom"),
	})

	if strings.Contains(m.View().Content, "searchboom") {
		t.Fatalf("search error leaked onto the installed tab:\n%s", m.View().Content)
	}

	m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyTab})
	if m.tab != TabSearch {
		t.Fatalf("tab = %v, want TabSearch", m.tab)
	}
	if !strings.Contains(m.View().Content, "searchboom") {
		t.Fatalf("search error missing on the search tab:\n%s", m.View().Content)
	}
}

func TestStartingLoadClearsThatTabsOldErrors(t *testing.T) {
	m := apply(t, New(), tea.WindowSizeMsg{Width: 100, Height: 30})
	m.managers = []pkgmgr.Manager{taggedManager{name: "winget"}}
	m.tab = TabUpdates

	m = apply(t, m, UpdatesMsg{Errs: []error{errors.New("oldboom")}})
	if !strings.Contains(m.View().Content, "oldboom") {
		t.Fatalf("updates error missing after failed load:\n%s", m.View().Content)
	}

	_ = m.startUpdates()
	if !m.loading {
		t.Fatal("startUpdates should mark the tab loading")
	}
	if strings.Contains(m.View().Content, "oldboom") {
		t.Fatalf("starting a new load kept the previous error:\n%s", m.View().Content)
	}
}

func TestOperationErrorIsTransient(t *testing.T) {
	m := readyModel(t)
	m = apply(t, m, OpDoneMsg{Op: pkgmgr.Op{Kind: pkgmgr.OpInstall}, Err: errors.New("opboom")})

	if !strings.Contains(m.View().Content, "opboom") {
		t.Fatalf("operation error missing from view:\n%s", m.View().Content)
	}

	m = apply(t, m, tea.KeyPressMsg{Code: 'j', Text: "j"})
	if strings.Contains(m.View().Content, "opboom") {
		t.Fatalf("operation error persisted after the next action:\n%s", m.View().Content)
	}
}

func TestGenuineLoadErrorStillVisibleOnItsTab(t *testing.T) {
	t.Run("keeps rows and shows warning", func(t *testing.T) {
		m := readyModel(t)
		m = apply(t, m, InstalledMsg{
			Packages: []pkgmgr.Package{},
			Errs:     []error{errors.New("winget: network down")},
		})

		view := m.View().Content
		if !strings.Contains(view, "winget: network down") {
			t.Fatalf("genuine installed load error missing:\n%s", view)
		}
		if !strings.Contains(view, "Git") {
			t.Fatalf("previous rows should remain visible:\n%s", view)
		}
	})

	t.Run("empty failed tab names retry", func(t *testing.T) {
		m := apply(t, New(), tea.WindowSizeMsg{Width: 100, Height: 30})
		m.managers = []pkgmgr.Manager{taggedManager{name: "winget"}}
		m = apply(t, m, InstalledMsg{
			Packages: []pkgmgr.Package{},
			Errs:     []error{errors.New("winget: network down")},
		})

		view := m.View().Content
		if !strings.Contains(view, "winget: network down") {
			t.Fatalf("genuine installed load error missing:\n%s", view)
		}
		if !strings.Contains(view, "retry") {
			t.Fatalf("error state should still name the next action:\n%s", view)
		}
	})
}
