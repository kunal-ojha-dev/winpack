package pkgmgrtest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"winpack/internal/pkgmgr"
	"winpack/internal/runner"
)

type stubManager struct {
	name        string
	info        pkgmgr.Info
	detectErr   error
	detectPanic any

	installed []pkgmgr.Package
	search    []pkgmgr.Package
	updates   []pkgmgr.Package
	readErr   error
	readPanic any

	writeErr   error
	writePanic any
}

func (s *stubManager) Name() string {
	if s.name == "" {
		return "stub"
	}
	return s.name
}

func (s *stubManager) Detect(context.Context) (pkgmgr.Info, error) {
	if s.detectPanic != nil {
		panic(s.detectPanic)
	}
	return s.info, s.detectErr
}

func (s *stubManager) Installed(context.Context) ([]pkgmgr.Package, error) {
	if s.readPanic != nil {
		panic(s.readPanic)
	}
	return s.installed, s.readErr
}

func (s *stubManager) Search(context.Context, string) ([]pkgmgr.Package, error) {
	if s.readPanic != nil {
		panic(s.readPanic)
	}
	return s.search, s.readErr
}

func (s *stubManager) Updates(context.Context) ([]pkgmgr.Package, error) {
	if s.readPanic != nil {
		panic(s.readPanic)
	}
	return s.updates, s.readErr
}

func (s *stubManager) Install(context.Context, pkgmgr.Package, io.Writer) error {
	if s.writePanic != nil {
		panic(s.writePanic)
	}
	return s.writeErr
}

func (s *stubManager) Uninstall(context.Context, pkgmgr.Package, io.Writer) error {
	if s.writePanic != nil {
		panic(s.writePanic)
	}
	return s.writeErr
}

func (s *stubManager) Upgrade(context.Context, pkgmgr.Package, io.Writer) error {
	if s.writePanic != nil {
		panic(s.writePanic)
	}
	return s.writeErr
}

func TestFakesPassConformance(t *testing.T) {
	t.Run("available CLI", func(t *testing.T) {
		m := &stubManager{
			name: "winget",
			info: pkgmgr.Info{Version: "1.9.0", Path: `C:\winget.exe`},
			installed: []pkgmgr.Package{
				{Name: "Git", ID: "Git.Git", Source: "winget", Installed: true},
				{Name: "7-Zip", ID: "7zip.7zip", Source: "winget", Installed: true},
			},
			search: nil,
			updates: []pkgmgr.Package{
				{Name: "Git", ID: "Git.Git", Source: "winget", Outdated: true},
			},
		}
		Run(t, m)
	})

	t.Run("missing CLI", func(t *testing.T) {
		m := &stubManager{
			name:      "choco",
			detectErr: fmt.Errorf("choco: %w", runner.ErrNotFound),
			readErr:   fmt.Errorf("choco: %w", runner.ErrNotFound),
			writeErr:  fmt.Errorf("choco install: %w", runner.ErrNotFound),
		}
		Run(t, m)
	})

	t.Run("empty result sets", func(t *testing.T) {
		m := &stubManager{
			name:      "store",
			info:      pkgmgr.Info{Path: `C:\store.exe`},
			search:    nil,
			installed: []pkgmgr.Package{},
			updates:   []pkgmgr.Package{},
		}
		Run(t, m)
	})
}

type captureReporter struct {
	failures []string
}

func (c *captureReporter) Helper() {}

func (c *captureReporter) Errorf(format string, args ...any) {
	c.failures = append(c.failures, fmt.Sprintf(format, args...))
}

func (c *captureReporter) Fatalf(format string, args ...any) {
	c.failures = append(c.failures, fmt.Sprintf(format, args...))
}

func (c *captureReporter) Logf(string, ...any) {}

func TestBadFakeFailsConformance(t *testing.T) {
	missing := func() *stubManager {
		return &stubManager{
			name:      "choco",
			detectErr: fmt.Errorf("choco: %w", runner.ErrNotFound),
			readErr:   fmt.Errorf("choco: %w", runner.ErrNotFound),
			writeErr:  fmt.Errorf("choco install: %w", runner.ErrNotFound),
		}
	}

	cases := []struct {
		name string
		make func() pkgmgr.Manager
		want string
	}{
		{
			name: "empty name",
			make: func() pkgmgr.Manager {
				m := missing()
				m.name = " "
				return m
			},
			want: "Name()",
		},
		{
			name: "detect empty path",
			make: func() pkgmgr.Manager {
				m := missing()
				m.detectErr = nil
				return m
			},
			want: "Info.Path is empty",
		},
		{
			name: "detect generic error",
			make: func() pkgmgr.Manager {
				m := missing()
				m.detectErr = errors.New("boom")
				return m
			},
			want: "runner.ErrNotFound",
		},
		{
			name: "detect panic",
			make: func() pkgmgr.Manager {
				m := missing()
				m.detectPanic = "kaboom"
				return m
			},
			want: "Detect panicked",
		},
		{
			name: "read non-sentinel error",
			make: func() pkgmgr.Manager {
				m := missing()
				m.readErr = errors.New("parse failed")
				return m
			},
			want: "non-sentinel error",
		},
		{
			name: "read panic",
			make: func() pkgmgr.Manager {
				m := missing()
				m.readPanic = "kaboom"
				return m
			},
			want: "panicked",
		},
		{
			name: "wrong source",
			make: func() pkgmgr.Manager {
				m := missing()
				m.detectErr = nil
				m.info.Path = `C:\choco.exe`
				m.readErr = nil
				m.search = []pkgmgr.Package{{Name: "Git", ID: "git", Source: "winget"}}
				return m
			},
			want: "Source",
		},
		{
			name: "empty search query returns rows",
			make: func() pkgmgr.Manager {
				m := missing()
				m.detectErr = nil
				m.info.Path = `C:\choco.exe`
				m.readErr = nil
				m.search = []pkgmgr.Package{{Name: "Git", ID: "git", Source: "choco"}}
				return m
			},
			want: `Search("") returned 1 rows`,
		},
		{
			name: "duplicate keys",
			make: func() pkgmgr.Manager {
				m := missing()
				m.detectErr = nil
				m.info.Path = `C:\choco.exe`
				m.readErr = nil
				m.installed = []pkgmgr.Package{
					{Name: "Git", ID: "git", Source: "choco"},
					{Name: "Git again", ID: "git", Source: "choco"},
				}
				return m
			},
			want: "duplicate Key",
		},
		{
			name: "write nil error with missing CLI",
			make: func() pkgmgr.Manager {
				m := missing()
				m.writeErr = nil
				return m
			},
			want: "returned nil error",
		},
		{
			name: "write generic error with missing CLI",
			make: func() pkgmgr.Manager {
				m := missing()
				m.writeErr = errors.New("boom")
				return m
			},
			want: "ErrNeedsElevation",
		},
		{
			name: "write panic with missing CLI",
			make: func() pkgmgr.Manager {
				m := missing()
				m.writePanic = "kaboom"
				return m
			},
			want: "panicked",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := &captureReporter{}
			run(rec, tc.make())

			if len(rec.failures) == 0 {
				t.Fatalf("broken fake passed conformance; want failure mentioning %q", tc.want)
			}
			joined := strings.Join(rec.failures, "\n")
			if !strings.Contains(joined, tc.want) {
				t.Fatalf("failures %q do not mention %q", joined, tc.want)
			}
		})
	}
}

func TestNilManagerFailsConformance(t *testing.T) {
	rec := &captureReporter{}
	run(rec, nil)
	if len(rec.failures) == 0 {
		t.Fatal("nil manager passed conformance")
	}
}
