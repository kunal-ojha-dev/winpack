package choco

import (
	"context"
	"io"
	"strings"
	"testing"

	"winpack/internal/pkgmgr"
	"winpack/internal/runner"
)

func TestUpdatesParsesOutdatedFixture(t *testing.T) {
	var gotSpec runner.Spec
	m := &manager{
		run: func(_ context.Context, spec runner.Spec, out io.Writer) (runner.Result, error) {
			gotSpec = spec
			_, _ = out.Write(readFixture(t, "testdata/outdated.txt"))
			return runner.Result{ExitCode: 0}, nil
		},
		lookPath: runner.LookPath,
	}

	pkgs, err := m.Updates(context.Background())
	if err != nil {
		t.Fatalf("updates: %v", err)
	}
	if strings.Join(gotSpec.Args, " ") != "outdated --limit-output" {
		t.Fatalf("unexpected args: %q", gotSpec.Args)
	}
	if len(pkgs) != 3 {
		t.Fatalf("want 3 outdated packages, got %d: %+v", len(pkgs), pkgs)
	}
	for _, pkg := range pkgs {
		if !pkg.Outdated || pkg.Latest == "" {
			t.Fatalf("outdated row missing Outdated/Latest: %+v", pkg)
		}
	}
	if pkgs[2].Name != "vlc" || pkgs[2].Latest != "3.0.21" {
		t.Fatalf("unexpected vlc row: %+v", pkgs[2])
	}
}

func TestUpdatesEmptyWhenNothingOutdated(t *testing.T) {
	m := &manager{
		run: func(context.Context, runner.Spec, io.Writer) (runner.Result, error) {
			return runner.Result{ExitCode: 0}, nil
		},
		lookPath: runner.LookPath,
	}

	pkgs, err := m.Updates(context.Background())
	if err != nil {
		t.Fatalf("updates: %v", err)
	}
	if len(pkgs) != 0 {
		t.Fatalf("want no outdated packages, got %+v", pkgs)
	}
}

func TestUpgradeAllRunsExpectedCommand(t *testing.T) {
	var gotSpec runner.Spec
	m := &manager{
		run: func(_ context.Context, spec runner.Spec, out io.Writer) (runner.Result, error) {
			gotSpec = spec
			_, _ = out.Write([]byte("upgraded\n"))
			return runner.Result{ExitCode: 0}, nil
		},
		lookPath: runner.LookPath,
	}

	bulk, ok := any(m).(pkgmgr.BulkUpgrader)
	if !ok {
		t.Fatal("choco manager must implement pkgmgr.BulkUpgrader")
	}
	if err := bulk.UpgradeAll(context.Background(), io.Discard); err != nil {
		t.Fatalf("upgrade all: %v", err)
	}
	if gotSpec.Name != source || strings.Join(gotSpec.Args, " ") != "upgrade all -y --no-progress" {
		t.Fatalf("unexpected spec: %+v", gotSpec)
	}
}
