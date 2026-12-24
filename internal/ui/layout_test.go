package ui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"winpack/internal/pkgmgr"
)

func TestLayoutAt80x24(t *testing.T) {
	m := New()
	m.managers = []pkgmgr.Manager{fakeManager{name: "winget"}}
	tableH, logH := m.layout(80, 24)

	if tableH != 12 || logH != 8 {
		t.Fatalf("layout(80, 24) = table %d, log %d; want 12, 8", tableH, logH)
	}
}

func TestLayoutAt200x50(t *testing.T) {
	m := New()
	m.managers = []pkgmgr.Manager{fakeManager{name: "winget"}}
	tableH, logH := m.layout(200, 50)

	if tableH < 1 {
		t.Fatalf("table height must stay positive, got %d", tableH)
	}
	if logH != 12 {
		t.Fatalf("log height should cap at 12 rows, got %d", logH)
	}
	if tableH != 34 {
		t.Fatalf("table height at 200x50 = %d, want 34", tableH)
	}
}

func TestLayoutTinyClampsToMinimum(t *testing.T) {
	m := New()
	for _, tc := range []struct {
		w, h int
	}{
		{20, 5},
		{20, 1},
		{0, 0},
		{10, -3},
	} {
		tableH, logH := m.layout(tc.w, tc.h)
		if tableH < 1 || logH < 0 {
			t.Fatalf("layout(%d, %d) = table %d, log %d; want table >= 1 and log >= 0",
				tc.w, tc.h, tableH, logH)
		}
	}

	tableH, logH := m.layout(20, 5)
	if tableH < 1 || logH < 0 {
		t.Fatalf("layout(20, 5) = table %d, log %d", tableH, logH)
	}
}

func TestViewNeverPanicsAcrossSizes(t *testing.T) {
	ready := func() Model {
		m := New()
		m.managers = []pkgmgr.Manager{fakeManager{name: "winget"}}
		return apply(t, m, InstalledMsg{Packages: []pkgmgr.Package{{
			Name: "Git", ID: "Git.Git", Version: "2.55.0", Latest: "2.56.1",
			Source: "winget", Installed: true, Outdated: true,
		}}})
	}
	loading := func() Model {
		m := New()
		m.loading = true
		return m
	}
	empty := func() Model {
		m := New()
		m.managers = []pkgmgr.Manager{fakeManager{name: "winget"}}
		return apply(t, m, InstalledMsg{Packages: []pkgmgr.Package{}})
	}
	errored := func() Model {
		m := New()
		m.managers = []pkgmgr.Manager{fakeManager{name: "winget"}}
		return apply(t, m, InstalledMsg{Errs: []error{errors.New("boom")}})
	}
	helpOpen := func() Model {
		m := ready()
		return apply(t, m, tea.KeyPressMsg{Code: '?', Text: "?"})
	}

	views := []struct {
		name string
		make func() Model
	}{
		{"ready", ready},
		{"loading", loading},
		{"empty", empty},
		{"error", errored},
		{"help", helpOpen},
	}

	for _, view := range views {
		for w := 10; w <= 300; w += 23 {
			for h := 5; h <= 100; h += 5 {
				m := view.make()
				m = apply(t, m, tea.WindowSizeMsg{Width: w, Height: h})
				if got := m.View().Content; got == "" {
					t.Fatalf("%s view at %dx%d is empty", view.name, w, h)
				}
			}
		}
	}
}

func TestStatesRenderExplicitly(t *testing.T) {
	m := New()
	m.managers = []pkgmgr.Manager{fakeManager{name: "winget"}}
	m = apply(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})

	if got := m.state(); got != StateEmpty {
		t.Fatalf("fresh model state = %v, want StateEmpty", got)
	}

	m = apply(t, m, InstalledMsg{Packages: []pkgmgr.Package{{
		Name: "Git", ID: "Git.Git", Source: "winget", Installed: true,
	}}})
	if got := m.state(); got != StateReady {
		t.Fatalf("populated model state = %v, want StateReady", got)
	}

	m = apply(t, m, InstalledMsg{Errs: []error{errors.New("boom")}})
	if got := m.state(); got != StateReady {
		t.Fatalf("rows plus error should stay StateReady, got %v", got)
	}

	empty := New()
	empty.managers = []pkgmgr.Manager{fakeManager{name: "winget"}}
	empty.loading = true
	if got := empty.state(); got != StateLoading {
		t.Fatalf("loading model state = %v, want StateLoading", got)
	}
	if !strings.Contains(empty.View().Content, "Loading") {
		t.Fatalf("loading state missing message:\n%s", empty.View().Content)
	}

	failed := New()
	failed.managers = []pkgmgr.Manager{fakeManager{name: "winget"}}
	failed = apply(t, failed, InstalledMsg{Errs: []error{errors.New("boom")}})
	if got := failed.state(); got != StateError {
		t.Fatalf("failed model state = %v, want StateError", got)
	}
	if view := failed.View().Content; !strings.Contains(view, "boom") || !strings.Contains(view, "retry") {
		t.Fatalf("error state should show the error and next action:\n%s", view)
	}
}
