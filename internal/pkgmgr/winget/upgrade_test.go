package winget

import (
	"context"
	"io"
	"strings"
	"testing"

	"winpack/internal/runner"
)

func TestUpdatesParsesUpgradeFixture(t *testing.T) {
	var gotSpec runner.Spec
	m := &manager{
		run: func(_ context.Context, spec runner.Spec, out io.Writer) (runner.Result, error) {
			gotSpec = spec
			_, _ = out.Write(readFixture(t, "testdata/upgrade.txt"))
			return runner.Result{ExitCode: 0}, nil
		},
		lookPath: runner.LookPath,
	}

	pkgs, err := m.Updates(context.Background())
	if err != nil {
		t.Fatalf("updates: %v", err)
	}
	if strings.Join(gotSpec.Args, " ") != "upgrade --include-unknown --disable-interactivity" {
		t.Fatalf("unexpected args: %q", gotSpec.Args)
	}
	if len(pkgs) != 3 {
		t.Fatalf("want 3 upgrades, got %d: %+v", len(pkgs), pkgs)
	}

	appInstaller := findByName(t, pkgs, "App Installer")
	if !appInstaller.Outdated || appInstaller.Latest != "1.29.380" {
		t.Fatalf("unexpected App Installer row: %+v", appInstaller)
	}
	for _, pkg := range pkgs {
		if !pkg.Outdated || pkg.Latest == "" {
			t.Fatalf("outdated row missing Outdated/Latest: %+v", pkg)
		}
	}
}

func TestUpdatesStopsAtFooterBeforeExplicitSection(t *testing.T) {
	output := "Name       Id      Version  Available  Source\n" +
		"-----------------------------------------------\n" +
		"Git        Git.Git 2.55.0   2.56.1     winget\n" +
		"1 upgrades available.\n\n" +
		"The following packages have an upgrade available, but require explicit targeting for upgrade:\n" +
		"Name  Id         Version  Available Source\n" +
		"-------------------------------------------\n" +
		"MSYS2 MSYS2.MSYS2 20260927 20261216  winget\n"

	m := &manager{
		run: func(_ context.Context, _ runner.Spec, out io.Writer) (runner.Result, error) {
			_, _ = out.Write([]byte(output))
			return runner.Result{ExitCode: 0}, nil
		},
		lookPath: runner.LookPath,
	}

	pkgs, err := m.Updates(context.Background())
	if err != nil {
		t.Fatalf("updates: %v", err)
	}
	if len(pkgs) != 1 || pkgs[0].ID != "Git.Git" {
		t.Fatalf("parser read past the upgrade footer: %+v", pkgs)
	}
}

func TestUpdatesEmptyWhenNoUpgradesFound(t *testing.T) {
	m := &manager{
		run: func(_ context.Context, _ runner.Spec, out io.Writer) (runner.Result, error) {
			_, _ = out.Write([]byte("No applicable upgrade found.\n"))
			return runner.Result{ExitCode: 0}, nil
		},
		lookPath: runner.LookPath,
	}

	pkgs, err := m.Updates(context.Background())
	if err != nil {
		t.Fatalf("updates: %v", err)
	}
	if len(pkgs) != 0 {
		t.Fatalf("want no upgrades, got %+v", pkgs)
	}
}
