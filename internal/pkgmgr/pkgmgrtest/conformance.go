// Package pkgmgrtest holds the conformance suite every package manager
// integration must pass.
package pkgmgrtest

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"winpack/internal/pkgmgr"
	"winpack/internal/runner"
)

// operationTimeout bounds each conformance probe so a hung CLI fails the
// suite instead of blocking the test binary.
const operationTimeout = 30 * time.Second

// reporter is the subset of *testing.T the checks need. Tests of the suite
// itself substitute a capturing reporter to observe expected failures.
type reporter interface {
	Helper()
	Errorf(format string, args ...any)
	Fatalf(format string, args ...any)
	Logf(format string, args ...any)
}

// Run exercises m against the Manager contract and fails t on every
// violation. It never performs a write when the manager's CLI is present:
// write assertions only run for a missing CLI, which must surface an error
// instead of touching the system.
func Run(t *testing.T, m pkgmgr.Manager) {
	t.Helper()
	run(t, m)
}

func run(t reporter, m pkgmgr.Manager) {
	t.Helper()

	if m == nil {
		t.Errorf("pkgmgrtest: manager is nil")
		return
	}

	name := m.Name()
	label := name
	if strings.TrimSpace(name) == "" {
		t.Errorf("pkgmgrtest: Name() must not be empty")
		label = "<unnamed>"
	}

	ctx, cancel := context.WithTimeout(context.Background(), operationTimeout)
	defer cancel()

	detect := safeDetect(ctx, m)
	cliMissing := false
	switch {
	case detect.panicked != nil:
		t.Errorf("pkgmgrtest: %s: Detect panicked: %v", label, detect.panicked)
	case detect.err != nil:
		if !errors.Is(detect.err, runner.ErrNotFound) {
			t.Errorf("pkgmgrtest: %s: Detect must return an error wrapping runner.ErrNotFound when the CLI is missing, got %v", label, detect.err)
		}
		cliMissing = true
	case strings.TrimSpace(detect.info.Path) == "":
		t.Errorf("pkgmgrtest: %s: Detect returned a nil error but Info.Path is empty", label)
	}

	checkRead(t, label, name, "Installed", safeInstalled(ctx, m))
	checkEmptySearch(t, label, name, safeSearch(ctx, m, ""))
	checkRead(t, label, name, "Updates", safeUpdates(ctx, m))

	if !cliMissing {
		// The CLI exists. Probing writes would install, remove, or upgrade
		// real software, so the missing-CLI error contract is left to
		// deployments where the executable is absent.
		t.Logf("pkgmgrtest: %s: CLI detected at %s; skipping destructive write probes", label, detect.info.Path)
		return
	}

	probe := pkgmgr.Package{Name: "winpack-conformance", ID: "winpack-conformance", Source: name}
	checkMissingWrite(t, label, "Install", safeInstall(ctx, m, probe))
	checkMissingWrite(t, label, "Uninstall", safeUninstall(ctx, m, probe))
	checkMissingWrite(t, label, "Upgrade", safeUpgrade(ctx, m, probe))
}

func isSentinel(err error) bool {
	return errors.Is(err, pkgmgr.ErrNotSupported) ||
		errors.Is(err, pkgmgr.ErrNeedsElevation) ||
		errors.Is(err, runner.ErrNotFound)
}

type readResult struct {
	pkgs     []pkgmgr.Package
	err      error
	panicked any
}

func checkRead(t reporter, label, name, call string, res readResult) {
	t.Helper()

	if res.panicked != nil {
		t.Errorf("pkgmgrtest: %s: %s panicked: %v", label, call, res.panicked)
		return
	}
	if res.err != nil {
		if !isSentinel(res.err) {
			t.Errorf("pkgmgrtest: %s: %s returned a non-sentinel error: %v", label, call, res.err)
		}
		return
	}

	seen := make(map[string]struct{}, len(res.pkgs))
	for i, pkg := range res.pkgs {
		if pkg.Source != name {
			t.Errorf("pkgmgrtest: %s: %s row %d Source = %q, want %q", label, call, i, pkg.Source, name)
		}
		key := pkg.Key()
		if _, dup := seen[key]; dup {
			t.Errorf("pkgmgrtest: %s: %s returned duplicate Key %q", label, call, key)
			continue
		}
		seen[key] = struct{}{}
	}
}

// checkEmptySearch enforces the Search("") contract: a blank query must
// return an empty slice or a sentinel error, never rows from a broad CLI
// search.
func checkEmptySearch(t reporter, label, name string, res readResult) {
	t.Helper()

	checkRead(t, label, name, `Search("")`, res)
	if res.panicked != nil || res.err != nil {
		return
	}
	if len(res.pkgs) > 0 {
		t.Errorf("pkgmgrtest: %s: Search(\"\") returned %d rows; want an empty slice or a sentinel error",
			label, len(res.pkgs))
	}
}

type writeResult struct {
	err      error
	panicked any
}

func checkMissingWrite(t reporter, label, call string, res writeResult) {
	t.Helper()

	if res.panicked != nil {
		t.Errorf("pkgmgrtest: %s: %s panicked when the CLI is missing: %v", label, call, res.panicked)
		return
	}
	if res.err == nil {
		t.Errorf("pkgmgrtest: %s: %s returned nil error when the CLI is missing", label, call)
		return
	}
	if !errors.Is(res.err, pkgmgr.ErrNeedsElevation) && !errors.Is(res.err, runner.ErrNotFound) {
		t.Errorf("pkgmgrtest: %s: %s must return ErrNeedsElevation or an error wrapping runner.ErrNotFound when the CLI is missing, got %v", label, call, res.err)
	}
}

type detectResult struct {
	info     pkgmgr.Info
	err      error
	panicked any
}

func safeDetect(ctx context.Context, m pkgmgr.Manager) (res detectResult) {
	defer func() {
		res.panicked = recover()
	}()
	res.info, res.err = m.Detect(ctx)
	return res
}

func safeInstalled(ctx context.Context, m pkgmgr.Manager) (res readResult) {
	defer func() {
		res.panicked = recover()
	}()
	res.pkgs, res.err = m.Installed(ctx)
	return res
}

func safeSearch(ctx context.Context, m pkgmgr.Manager, query string) (res readResult) {
	defer func() {
		res.panicked = recover()
	}()
	res.pkgs, res.err = m.Search(ctx, query)
	return res
}

func safeUpdates(ctx context.Context, m pkgmgr.Manager) (res readResult) {
	defer func() {
		res.panicked = recover()
	}()
	res.pkgs, res.err = m.Updates(ctx)
	return res
}

func safeInstall(ctx context.Context, m pkgmgr.Manager, pkg pkgmgr.Package) (res writeResult) {
	defer func() {
		res.panicked = recover()
	}()
	res.err = m.Install(ctx, pkg, io.Discard)
	return res
}

func safeUninstall(ctx context.Context, m pkgmgr.Manager, pkg pkgmgr.Package) (res writeResult) {
	defer func() {
		res.panicked = recover()
	}()
	res.err = m.Uninstall(ctx, pkg, io.Discard)
	return res
}

func safeUpgrade(ctx context.Context, m pkgmgr.Manager, pkg pkgmgr.Package) (res writeResult) {
	defer func() {
		res.panicked = recover()
	}()
	res.err = m.Upgrade(ctx, pkg, io.Discard)
	return res
}
