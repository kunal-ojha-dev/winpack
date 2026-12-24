package pkgmgr

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

type parallelFake struct {
	name  string
	pkgs  []Package
	err   error
	delay time.Duration
}

func (f parallelFake) Name() string { return f.name }

func (f parallelFake) Detect(context.Context) (Info, error) { return Info{}, nil }

func (f parallelFake) Installed(ctx context.Context) ([]Package, error) {
	return f.wait(ctx)
}

func (f parallelFake) Search(ctx context.Context, _ string) ([]Package, error) {
	return f.wait(ctx)
}

func (f parallelFake) Updates(ctx context.Context) ([]Package, error) {
	return f.wait(ctx)
}

func (f parallelFake) wait(ctx context.Context) ([]Package, error) {
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if f.err != nil {
		return nil, f.err
	}
	return f.pkgs, nil
}

func (parallelFake) Install(context.Context, Package, io.Writer) error { return nil }
func (parallelFake) Uninstall(context.Context, Package, io.Writer) error {
	return nil
}
func (parallelFake) Upgrade(context.Context, Package, io.Writer) error { return nil }

func TestInstalledAllReturnsPartialResults(t *testing.T) {
	managers := []Manager{
		parallelFake{name: "winget", pkgs: []Package{
			{Name: "Git", ID: "Git.Git", Source: "winget", Installed: true},
		}},
		parallelFake{name: "choco", err: errors.New("boom")},
		parallelFake{name: "scoop", pkgs: []Package{
			{Name: "git", ID: "git", Source: "scoop", Installed: true},
		}},
	}

	pkgs, errs := InstalledAll(context.Background(), managers)

	if len(pkgs) != 2 {
		t.Fatalf("want 2 packages from healthy managers, got %d: %+v", len(pkgs), pkgs)
	}
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "choco") {
		t.Fatalf("want one choco error, got %v", errs)
	}
	if pkgs[0].Source != "scoop" || pkgs[1].Source != "winget" {
		t.Fatalf("packages should be sorted by source then name, got %+v", pkgs)
	}
}

func TestInstalledAllRespectsPerManagerTimeout(t *testing.T) {
	managers := []Manager{
		parallelFake{name: "slow", delay: 5 * time.Second, pkgs: []Package{
			{Name: "TooSlow", ID: "too-slow", Source: "slow"},
		}},
		parallelFake{name: "fast", pkgs: []Package{
			{Name: "Fast", ID: "fast", Source: "fast"},
		}},
	}

	start := time.Now()
	pkgs, errs := installedAll(context.Background(), managers, 50*time.Millisecond)
	elapsed := time.Since(start)

	if elapsed > 2*time.Second {
		t.Fatalf("timeout was not enforced; elapsed %v", elapsed)
	}
	if len(pkgs) != 1 || pkgs[0].ID != "fast" {
		t.Fatalf("want only the fast manager's package, got %+v", pkgs)
	}
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "slow") {
		t.Fatalf("want a slow manager error, got %v", errs)
	}
	if !errors.Is(errs[0], context.DeadlineExceeded) {
		t.Fatalf("timeout error should wrap context.DeadlineExceeded, got %v", errs[0])
	}
}

func TestInstalledAllDedupesByKey(t *testing.T) {
	managers := []Manager{
		parallelFake{name: "winget", pkgs: []Package{
			{Name: "Git", ID: "Git.Git", Source: "winget", Version: "2.55.0", Installed: true},
			{Name: "Git", ID: "Git.Git", Source: "winget", Version: "2.56.1", Installed: true},
		}},
		parallelFake{name: "scoop", pkgs: []Package{
			{Name: "Git", ID: "Git.Git", Source: "scoop", Version: "2.55.0", Installed: true},
		}},
	}

	pkgs, errs := InstalledAll(context.Background(), managers)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(pkgs) != 2 {
		t.Fatalf("want one winget Git and one scoop Git, got %d: %+v", len(pkgs), pkgs)
	}
	seen := map[string]bool{}
	for _, pkg := range pkgs {
		if seen[pkg.Key()] {
			t.Fatalf("duplicate key %q in %+v", pkg.Key(), pkgs)
		}
		seen[pkg.Key()] = true
	}
}

func TestSearchAllForwardsQueryAndSorts(t *testing.T) {
	var gotQuery string
	manager := queryRecorder{name: "winget", query: &gotQuery, pkgs: []Package{
		{Name: "Zeta", ID: "zeta", Source: "winget"},
		{Name: "Alpha", ID: "alpha", Source: "winget"},
	}}

	pkgs, errs := SearchAll(context.Background(), []Manager{manager}, "git")
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if gotQuery != "git" {
		t.Fatalf("query = %q, want git", gotQuery)
	}
	if len(pkgs) != 2 || pkgs[0].Name != "Alpha" || pkgs[1].Name != "Zeta" {
		t.Fatalf("want sorted packages, got %+v", pkgs)
	}
}

type queryRecorder struct {
	name  string
	query *string
	pkgs  []Package
}

func (q queryRecorder) Name() string { return q.name }
func (queryRecorder) Detect(context.Context) (Info, error) {
	return Info{}, nil
}
func (q queryRecorder) Installed(context.Context) ([]Package, error) { return nil, nil }
func (q queryRecorder) Search(_ context.Context, query string) ([]Package, error) {
	*q.query = query
	return q.pkgs, nil
}
func (queryRecorder) Updates(context.Context) ([]Package, error)          { return nil, nil }
func (queryRecorder) Install(context.Context, Package, io.Writer) error   { return nil }
func (queryRecorder) Uninstall(context.Context, Package, io.Writer) error { return nil }
func (queryRecorder) Upgrade(context.Context, Package, io.Writer) error   { return nil }
