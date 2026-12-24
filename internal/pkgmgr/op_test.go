package pkgmgr_test

import (
	"slices"
	"strings"
	"testing"

	"winpack/internal/pkgmgr"
	"winpack/internal/pkgmgr/choco"
	"winpack/internal/pkgmgr/scoop"
	"winpack/internal/pkgmgr/store"
	"winpack/internal/pkgmgr/winget"
)

func argsFor(t *testing.T, manager pkgmgr.Manager, kind pkgmgr.OpKind, pkg pkgmgr.Package) ([]string, bool) {
	t.Helper()

	builder, ok := manager.(pkgmgr.ArgBuilder)
	if !ok {
		t.Fatalf("%s does not implement pkgmgr.ArgBuilder", manager.Name())
	}

	args, needsAdmin := builder.ArgsFor(kind, pkg)
	if len(args) == 0 {
		t.Fatalf("%s returned no args for %s", manager.Name(), kind)
	}
	return args, needsAdmin
}

func contains(args []string, want string) bool {
	return slices.Contains(args, want)
}

func TestArgsForMatchesReferenceTable(t *testing.T) {
	pkg := pkgmgr.Package{ID: "Git.Git", Source: "winget"}

	cases := []struct {
		name  string
		mgr   pkgmgr.Manager
		kind  pkgmgr.OpKind
		want  []string
		admin bool
	}{
		{
			name: "winget install",
			mgr:  winget.New(),
			kind: pkgmgr.OpInstall,
			want: []string{
				"install", "--id", "Git.Git", "-e", "--source", "winget",
				"--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity",
			},
		},
		{
			name: "winget uninstall",
			mgr:  winget.New(),
			kind: pkgmgr.OpUninstall,
			want: []string{"uninstall", "--id", "Git.Git", "-e", "--disable-interactivity"},
		},
		{
			name: "winget upgrade",
			mgr:  winget.New(),
			kind: pkgmgr.OpUpgrade,
			want: []string{
				"upgrade", "--id", "Git.Git", "-e",
				"--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity",
			},
		},
		{
			name:  "choco install",
			mgr:   choco.New(),
			kind:  pkgmgr.OpInstall,
			want:  []string{"install", "Git.Git", "-y", "--no-progress"},
			admin: true,
		},
		{
			name:  "choco uninstall",
			mgr:   choco.New(),
			kind:  pkgmgr.OpUninstall,
			want:  []string{"uninstall", "Git.Git", "-y", "--no-progress"},
			admin: true,
		},
		{
			name:  "choco upgrade",
			mgr:   choco.New(),
			kind:  pkgmgr.OpUpgrade,
			want:  []string{"upgrade", "Git.Git", "-y", "--no-progress"},
			admin: true,
		},
		{
			name: "scoop install",
			mgr:  scoop.New(),
			kind: pkgmgr.OpInstall,
			want: []string{"install", "Git.Git"},
		},
		{
			name: "scoop uninstall",
			mgr:  scoop.New(),
			kind: pkgmgr.OpUninstall,
			want: []string{"uninstall", "Git.Git"},
		},
		{
			name: "scoop upgrade",
			mgr:  scoop.New(),
			kind: pkgmgr.OpUpgrade,
			want: []string{"update", "Git.Git"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, admin := argsFor(t, tc.mgr, tc.kind, pkg)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("args mismatch:\n got %q\nwant %q", got, tc.want)
			}
			if admin != tc.admin {
				t.Fatalf("needsAdmin = %v, want %v", admin, tc.admin)
			}
		})
	}
}

func TestWingetArgsKeepPackageNameAsOneElement(t *testing.T) {
	const hostile = `My Pkg "x" 日本語 & calc`

	args, admin := argsFor(t, winget.New(), pkgmgr.OpInstall, pkgmgr.Package{ID: hostile, Source: "winget"})
	if !contains(args, hostile) {
		t.Fatalf("package id was split or altered: %q", args)
	}
	if contains(args, "cmd") || contains(args, "/c") || contains(args, "powershell") {
		t.Fatalf("args must not route through a shell: %q", args)
	}
	if admin {
		t.Fatal("winget writes are per-user in v1")
	}
}

func TestEveryManagerKeepsHostileNameAsOneElement(t *testing.T) {
	const hostile = `Weird; & "quoted" 日本語`

	for _, manager := range []pkgmgr.Manager{winget.New(), choco.New(), scoop.New(), store.New()} {
		for _, kind := range []pkgmgr.OpKind{pkgmgr.OpInstall, pkgmgr.OpUninstall, pkgmgr.OpUpgrade} {
			args, _ := argsFor(t, manager, kind, pkgmgr.Package{ID: hostile, Source: manager.Name()})
			if !contains(args, hostile) {
				t.Fatalf("%s %s split the package name: %q", manager.Name(), kind, args)
			}
			for _, banned := range []string{"cmd", "/c", "powershell", "-Command"} {
				if contains(args, banned) {
					t.Fatalf("%s %s routed through a shell: %q", manager.Name(), kind, args)
				}
			}
		}
	}
}

func TestWingetAndChocoWritesAreExplicitlyNonInteractive(t *testing.T) {
	for _, kind := range []pkgmgr.OpKind{pkgmgr.OpInstall, pkgmgr.OpUninstall, pkgmgr.OpUpgrade} {
		if args, _ := argsFor(t, winget.New(), kind, pkgmgr.Package{ID: "Git.Git", Source: "winget"}); !contains(args, "--disable-interactivity") {
			t.Errorf("winget %s can prompt: %q", kind, args)
		}
		if args, _ := argsFor(t, choco.New(), kind, pkgmgr.Package{ID: "git"}); !contains(args, "-y") {
			t.Errorf("choco %s can prompt: %q", kind, args)
		}
	}
}

func TestScoopWritesAvoidElevationAndPurgeFlags(t *testing.T) {
	// Scoop exposes no -y/--disable-interactivity switch. Its write
	// subcommands do not read stdin, and v1 must not add global or purge
	// behaviour the user did not ask for.
	for _, kind := range []pkgmgr.OpKind{pkgmgr.OpInstall, pkgmgr.OpUninstall, pkgmgr.OpUpgrade} {
		args, admin := argsFor(t, scoop.New(), kind, pkgmgr.Package{ID: "jq"})
		if admin {
			t.Fatalf("scoop %s must never request elevation: %q", kind, args)
		}
		for _, banned := range []string{"-g", "--global", "-p", "--purge"} {
			if contains(args, banned) {
				t.Errorf("scoop %s added %q without user intent: %q", kind, banned, args)
			}
		}
	}
}

func TestUnknownOpKindReturnsNoArgs(t *testing.T) {
	builder := winget.New().(pkgmgr.ArgBuilder)

	args, admin := builder.ArgsFor(pkgmgr.OpKind(99), pkgmgr.Package{ID: "Git.Git"})
	if args != nil || admin {
		t.Fatalf("unknown kind must not invent a command: %q admin=%v", args, admin)
	}
}

func TestOpCommandQuotesForDisplay(t *testing.T) {
	op := pkgmgr.Op{
		Kind:    pkgmgr.OpInstall,
		Manager: winget.New(),
		Package: pkgmgr.Package{ID: "My Pkg"},
		Args:    []string{"install", "--id", "My Pkg"},
	}

	got := op.Command()
	if !strings.HasPrefix(got, "winget install") {
		t.Fatalf("unexpected command: %q", got)
	}
	if !strings.Contains(got, `"My Pkg"`) {
		t.Fatalf("spaces should be visible in the display: %q", got)
	}
	if strings.Contains(got, "cmd") || strings.Contains(got, "/c") {
		t.Fatalf("display must not advertise a shell: %q", got)
	}
}

func TestOpCommandWithoutManagerDoesNotPanic(t *testing.T) {
	if got := (pkgmgr.Op{Args: []string{"install"}}).Command(); !strings.HasPrefix(got, "?") {
		t.Fatalf("want a placeholder manager, got %q", got)
	}
}

func TestOpKindString(t *testing.T) {
	for kind, want := range map[pkgmgr.OpKind]string{
		pkgmgr.OpInstall:   "install",
		pkgmgr.OpUninstall: "uninstall",
		pkgmgr.OpUpgrade:   "upgrade",
		pkgmgr.OpKind(99):  "unknown",
	} {
		if got := kind.String(); got != want {
			t.Errorf("%d.String() = %q, want %q", kind, got, want)
		}
	}
}
