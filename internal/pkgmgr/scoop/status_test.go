package scoop

import (
	"context"
	"io"
	"strings"
	"testing"

	"winpack/internal/runner"
)

func TestUpdatesParsesStatusFixture(t *testing.T) {
	var gotSpec runner.Spec
	m := &manager{
		run: func(_ context.Context, spec runner.Spec, out io.Writer) (runner.Result, error) {
			gotSpec = spec
			_, _ = out.Write(readFixture(t, "testdata/status.txt"))
			return runner.Result{ExitCode: 0}, nil
		},
		lookPath: runner.LookPath,
	}

	pkgs, err := m.Updates(context.Background())
	if err != nil {
		t.Fatalf("updates: %v", err)
	}
	if strings.Join(gotSpec.Args, " ") != "status" {
		t.Fatalf("unexpected args: %q", gotSpec.Args)
	}

	byName := make(map[string]bool)
	var outdated int
	for _, pkg := range pkgs {
		if pkg.Outdated {
			outdated++
			if pkg.Latest == "" {
				t.Fatalf("outdated package missing Latest: %+v", pkg)
			}
		}
		byName[pkg.Name] = true
	}
	if outdated != 2 {
		t.Fatalf("want 2 outdated packages, got %d: %+v", outdated, pkgs)
	}
	if !byName["7zip"] || !byName["vlc"] {
		t.Fatalf("expected 7zip and vlc in %+v", pkgs)
	}
	if pkgs[0].Latest != "24.09" {
		t.Fatalf("want 7zip latest 24.09, got %+v", pkgs[0])
	}
}

func TestUpdatesEmptyWhenNothingOutdated(t *testing.T) {
	m := &manager{
		run: func(_ context.Context, _ runner.Spec, out io.Writer) (runner.Result, error) {
			_, _ = out.Write([]byte("Name Installed Version Latest Version Missing Dependencies Info\n" +
				"---- ----------------- -------------- -------------------- ----\n"))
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
