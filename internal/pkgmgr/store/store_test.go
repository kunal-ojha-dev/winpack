package store

import (
	"context"
	"fmt"
	"io"
	"slices"
	"testing"

	"winpack/internal/pkgmgr"
	"winpack/internal/pkgmgr/pkgmgrtest"
	"winpack/internal/pkgmgr/winget"
	"winpack/internal/runner"
)

const (
	// msstore list output can omit Available and Source.
	listFixture = `Name      Id        Version
--------------------------------
Git       Git.Git   2.55.0
`

	// msstore search output has only Name, Id, and Version.
	searchFixture = `Name      Id        Version
--------------------------------
Git       Git.Git   2.55.0
`

	// msstore upgrade output can omit Source.
	upgradeFixture = `Name      Id        Version  Available
-------------------------------------------
Git       Git.Git   2.55.0   2.56.1
`
)

func fakeDeps(t *testing.T, got *runner.Spec) winget.Deps {
	t.Helper()
	return winget.Deps{
		LookPath: func(name string) (string, error) {
			if name != "winget" {
				return "", fmt.Errorf("unexpected executable lookup %q", name)
			}
			return `C:\winget.exe`, nil
		},
		Run: func(_ context.Context, spec runner.Spec, out io.Writer) (runner.Result, error) {
			if got != nil {
				*got = spec
			}
			if len(spec.Args) == 0 {
				return runner.Result{ExitCode: 1}, fmt.Errorf("missing args")
			}
			switch spec.Args[0] {
			case "--version":
				_, _ = io.WriteString(out, "v1.9.0\n")
			case "list":
				_, _ = io.WriteString(out, listFixture)
			case "search":
				_, _ = io.WriteString(out, searchFixture)
			case "upgrade":
				_, _ = io.WriteString(out, upgradeFixture)
			default:
				return runner.Result{ExitCode: 1}, fmt.Errorf("unexpected args %q", spec.Args)
			}
			return runner.Result{}, nil
		},
	}
}

func TestStoreSearchAddsSourceFlag(t *testing.T) {
	var got runner.Spec
	m := newManager(fakeDeps(t, &got))

	if _, err := m.Search(context.Background(), "git"); err != nil {
		t.Fatalf("search: %v", err)
	}

	if got.Name != "winget" {
		t.Fatalf("store should delegate to winget, got executable %q", got.Name)
	}
	want := []string{
		"search", "git", "--source", "msstore",
		"--accept-source-agreements", "--disable-interactivity",
	}
	if !slices.Equal(got.Args, want) {
		t.Fatalf("args mismatch:\n got %q\nwant %q", got.Args, want)
	}
}

func TestStoreBlankSearchSkipsCLI(t *testing.T) {
	called := false
	deps := winget.Deps{
		LookPath: func(string) (string, error) { return `C:\winget.exe`, nil },
		Run: func(context.Context, runner.Spec, io.Writer) (runner.Result, error) {
			called = true
			return runner.Result{ExitCode: 1}, fmt.Errorf("CLI must not run for a blank query")
		},
	}
	m := newManager(deps)

	for _, query := range []string{"", "  \t"} {
		pkgs, err := m.Search(context.Background(), query)
		if err != nil {
			t.Fatalf("Search(%q): unexpected error %v", query, err)
		}
		if len(pkgs) != 0 {
			t.Fatalf("Search(%q) returned %d rows, want none", query, len(pkgs))
		}
	}
	if called {
		t.Fatal("store search ran the CLI for a blank query")
	}
}

func TestStorePackagesAreTaggedStore(t *testing.T) {
	m := newManager(fakeDeps(t, nil))
	ctx := context.Background()

	results := map[string][]pkgmgr.Package{}
	var err error
	if results["Installed"], err = m.Installed(ctx); err != nil {
		t.Fatalf("installed: %v", err)
	}
	if results["Search"], err = m.Search(ctx, "git"); err != nil {
		t.Fatalf("search: %v", err)
	}
	if results["Updates"], err = m.Updates(ctx); err != nil {
		t.Fatalf("updates: %v", err)
	}

	for label, pkgs := range results {
		if len(pkgs) == 0 {
			t.Fatalf("%s returned no packages", label)
		}
		for i, pkg := range pkgs {
			if pkg.Source != "store" {
				t.Errorf("%s row %d Source = %q, want store", label, i, pkg.Source)
			}
		}
	}

	// Install for a store package must target the msstore feed, not "store".
	builder, ok := m.(pkgmgr.ArgBuilder)
	if !ok {
		t.Fatal("store manager does not implement ArgBuilder")
	}
	args, admin := builder.ArgsFor(pkgmgr.OpInstall, results["Search"][0])
	if admin {
		t.Fatal("store writes must not request elevation")
	}
	if !slices.Contains(args, "msstore") {
		t.Fatalf("store install args missing msstore source: %q", args)
	}
}

func TestStorePassesConformance(t *testing.T) {
	t.Run("fake CLI", func(t *testing.T) {
		pkgmgrtest.Run(t, newManager(fakeDeps(t, nil)))
	})

	t.Run("missing CLI", func(t *testing.T) {
		notFound := fmt.Errorf("winget: %w", runner.ErrNotFound)
		pkgmgrtest.Run(t, newManager(winget.Deps{
			LookPath: func(string) (string, error) { return "", notFound },
			Run: func(context.Context, runner.Spec, io.Writer) (runner.Result, error) {
				return runner.Result{ExitCode: -1}, notFound
			},
		}))
	})
}

func TestStoreName(t *testing.T) {
	m := newManager(winget.Deps{})
	if m.Name() != "store" {
		t.Fatalf("Name() = %q, want store", m.Name())
	}
}

func TestStoreTableErrorNamesStoreOnce(t *testing.T) {
	deps := winget.Deps{
		LookPath: func(string) (string, error) { return `C:\winget.exe`, nil },
		Run: func(_ context.Context, _ runner.Spec, out io.Writer) (runner.Result, error) {
			_, _ = io.WriteString(out, "not a table\r\n")
			return runner.Result{}, nil
		},
	}
	m := newManager(deps)

	_, err := m.Search(context.Background(), "git")
	if err == nil {
		t.Fatal("want error for output without a table header")
	}
	if got, want := err.Error(), "store: table header not found"; got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
}
