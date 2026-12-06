package winget

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"

	"winpack/internal/pkgmgr"
	"winpack/internal/runner"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()

	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return data
}

func findByName(t *testing.T, pkgs []pkgmgr.Package, name string) pkgmgr.Package {
	t.Helper()

	for _, pkg := range pkgs {
		if pkg.Name == name {
			return pkg
		}
	}
	t.Fatalf("package %q not found in %v", name, pkgs)
	return pkgmgr.Package{}
}

func TestParseTableSearch(t *testing.T) {
	got, err := parseTable(readFixture(t, "testdata/search.txt"), []string{"Name", "Id", "Version", "Source"})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("want 3 results, got %d: %+v", len(got), got)
	}

	first := got[0]
	if first.Name != "7-Zip" || first.ID != "7zip.7zip" || first.Version != "26.06" {
		t.Fatalf("unexpected package: %+v", first)
	}
	if first.Source != source || first.Installed || first.Outdated || first.Truncated {
		t.Fatalf("unexpected flags: %+v", first)
	}
}

func TestParseTableList(t *testing.T) {
	got, err := parseTable(readFixture(t, "testdata/list.txt"), []string{"Name", "Id", "Version", "Available", "Source"})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(got) != 7 {
		t.Fatalf("want 7 packages, got %d: %+v", len(got), got)
	}

	appInstaller := findByName(t, got, "App Installer")
	if appInstaller.ID != "Microsoft.AppInstaller" || appInstaller.Version != "1.29.379.0" || appInstaller.Latest != "1.29.380" {
		t.Fatalf("unexpected package: %+v", appInstaller)
	}
	if !appInstaller.Installed || !appInstaller.Outdated {
		t.Fatalf("want outdated installed package: %+v", appInstaller)
	}

	amd := findByName(t, got, "AMD Radeon Software")
	if amd.Version != "10.20.40028.0" || amd.Latest != "" {
		t.Fatalf("unexpected package: %+v", amd)
	}
	if !amd.Installed || amd.Outdated {
		t.Fatalf("a package without Available is not outdated: %+v", amd)
	}

	if bun := findByName(t, got, "Bun"); bun.Version != "Unknown" {
		t.Fatalf("want Unknown version, got %+v", bun)
	}
}

func TestParseTableSkipsProgressNoise(t *testing.T) {
	data := []byte("-\r\n\\\r\n   ██████▒▒▒▒  50%\r\n" +
		"Name      Id        Version\r\n" +
		"--------------------------\r\n" +
		"   ██████▒▒▒▒  80%\r\n" +
		"Foo       Foo.Bar   1.0\r\n")

	got, err := parseTable(data, []string{"Name", "Id", "Version"})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("noise became a package: %+v", got)
	}
	if pkg := got[0]; pkg.Name != "Foo" || pkg.ID != "Foo.Bar" || pkg.Version != "1.0" {
		t.Fatalf("unexpected package: %+v", pkg)
	}
}

func TestParseTableNoHeaderReturnsError(t *testing.T) {
	_, err := parseTable([]byte("just some text\r\n"), []string{"Name", "Id", "Version"})
	if err == nil {
		t.Fatal("want error when the table header is missing")
	}
	if !strings.Contains(err.Error(), "header") {
		t.Fatalf("error should mention the header, got %v", err)
	}
}

func TestParseTableTruncatedRow(t *testing.T) {
	data := []byte("Name      Id        Version\r\n" +
		"---------------------------\r\n" +
		"VeryLong… Foo.Bar   1.0\r\n")

	got, err := parseTable(data, []string{"Name", "Id", "Version"})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("want one best-effort row, got %+v", got)
	}

	pkg := got[0]
	if pkg.Name != "VeryLong" || pkg.ID != "Foo.Bar" || pkg.Version != "1.0" {
		t.Fatalf("unexpected package: %+v", pkg)
	}
	if !pkg.Truncated {
		t.Fatal("an ellipsis must mark the row truncated")
	}
}

func TestParseTableSkipsFooter(t *testing.T) {
	got, err := parseTable(readFixture(t, "testdata/upgrade.txt"), []string{"Name", "Id", "Version", "Available", "Source"})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("want 3 rows and no footer, got %d: %+v", len(got), got)
	}

	openAL := findByName(t, got, "OpenAL")
	if openAL.Version != "Unknown" || openAL.Latest != "1.1" || !openAL.Outdated {
		t.Fatalf("unexpected package: %+v", openAL)
	}
}

func TestInstalledRunsExpectedCommand(t *testing.T) {
	var gotSpec runner.Spec
	m := &manager{
		run: func(_ context.Context, spec runner.Spec, out io.Writer) (runner.Result, error) {
			gotSpec = spec
			_, _ = out.Write(readFixture(t, "testdata/list.txt"))
			return runner.Result{ExitCode: 0}, nil
		},
		lookPath: runner.LookPath,
	}

	pkgs, err := m.Installed(context.Background())
	if err != nil {
		t.Fatalf("installed: %v", err)
	}
	if strings.Join(gotSpec.Args, " ") != "list --disable-interactivity" {
		t.Fatalf("unexpected args: %q", gotSpec.Args)
	}
	if len(pkgs) != 7 || !pkgs[0].Installed {
		t.Fatalf("want installed packages, got %+v", pkgs)
	}
}

func TestSearchRunsExpectedCommand(t *testing.T) {
	var gotSpec runner.Spec
	m := &manager{
		run: func(_ context.Context, spec runner.Spec, out io.Writer) (runner.Result, error) {
			gotSpec = spec
			_, _ = out.Write(readFixture(t, "testdata/search.txt"))
			return runner.Result{ExitCode: 0}, nil
		},
		lookPath: runner.LookPath,
	}

	if _, err := m.Search(context.Background(), "git"); err != nil {
		t.Fatalf("search: %v", err)
	}
	if strings.Join(gotSpec.Args, " ") != "search git --accept-source-agreements --disable-interactivity" {
		t.Fatalf("unexpected args: %q", gotSpec.Args)
	}
}

func TestUpdatesRunsExpectedCommand(t *testing.T) {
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
		t.Fatalf("want 3 upgrades, got %d", len(pkgs))
	}
	for _, pkg := range pkgs {
		if !pkg.Outdated {
			t.Fatalf("%s came from `winget upgrade` but is not marked outdated", pkg.Name)
		}
	}
}

func TestDetectStripsLeadingV(t *testing.T) {
	m := &manager{
		run: func(_ context.Context, _ runner.Spec, out io.Writer) (runner.Result, error) {
			_, _ = out.Write([]byte("v1.29.380\r\n"))
			return runner.Result{ExitCode: 0}, nil
		},
		lookPath: func(string) (string, error) { return `C:\fake\winget.exe`, nil },
	}

	info, err := m.Detect(context.Background())
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if info.Version != "1.29.380" {
		t.Fatalf("want version 1.29.380, got %q", info.Version)
	}
	if info.NeedsAdmin {
		t.Fatal("winget does not require elevation for a per-user install")
	}
}
