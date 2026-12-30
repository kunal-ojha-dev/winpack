package scoop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"winpack/internal/pkgmgr"
	"winpack/internal/runner"
)

func readFixture(t testing.TB, name string) []byte {
	t.Helper()

	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return data
}

func TestParseList(t *testing.T) {
	got, err := parseList(readFixture(t, "testdata/list.txt"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 packages, got %d: %+v", len(got), got)
	}

	first := got[0]
	if first.Name != "7zip" || first.ID != "7zip" || first.Version != "24.09" {
		t.Fatalf("unexpected package: %+v", first)
	}
	if first.Source != source || !first.Installed || first.Outdated {
		t.Fatalf("unexpected flags: %+v", first)
	}

	second := got[1]
	if second.Name != "arke" || second.Version != "0.11.0" {
		t.Fatalf("unexpected package: %+v", second)
	}
}

func TestParseSearch(t *testing.T) {
	got, err := parseSearch(readFixture(t, "testdata/search.txt"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 results, got %d: %+v", len(got), got)
	}

	first := got[0]
	if first.Name != "7zip" || first.ID != "main/7zip" || first.Version != "26.06" {
		t.Fatalf("unexpected package: %+v", first)
	}
	if first.Source != source || first.Installed {
		t.Fatalf("search results must not be installed: %+v", first)
	}

	if got[1].ID != "main/7zip19.00-helper" {
		t.Fatalf("want main/7zip19.00-helper, got %q", got[1].ID)
	}
}

func TestParseSearchOtherBucketsIsEmpty(t *testing.T) {
	got, err := parseSearch(readFixture(t, "testdata/search_other_buckets.txt"))
	if err != nil {
		t.Fatalf("other-buckets output should not error: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("other-buckets output should produce no local results, got %+v", got)
	}
}

func TestParseStatus(t *testing.T) {
	got, err := parseStatus(readFixture(t, "testdata/status.txt"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("want 3 packages, got %d: %+v", len(got), got)
	}

	first := got[0]
	if first.Name != "7zip" || first.Version != "24.08" || first.Latest != "24.09" {
		t.Fatalf("unexpected versions: %+v", first)
	}
	if !first.Outdated || !first.Installed {
		t.Fatalf("want outdated installed package: %+v", first)
	}

	if got[1].Name != "vlc" || !got[1].Outdated {
		t.Fatalf("unexpected package: %+v", got[1])
	}

	last := got[2]
	if last.Name != "git" || last.Latest != "" || last.Outdated {
		t.Fatalf("a package without a latest version is not outdated: %+v", last)
	}
}

func TestParseIgnoresBannerLines(t *testing.T) {
	noise := "'scoop' is not recognized as an internal or external command,\r\n" +
		"operable program or batch file.\r\n\r\n"
	data := append([]byte(noise), readFixture(t, "testdata/list.txt")...)

	got, err := parseList(data)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("banner became a package; got %d entries: %+v", len(got), got)
	}
}

func TestParseMalformedReturnsError(t *testing.T) {
	data := []byte("Name Version Source Updated Info\r\n" +
		"---- ------- ------ ------- ----\r\n" +
		"nope\r\n")

	_, err := parseList(data)
	if err == nil {
		t.Fatal("want error for a row without a version")
	}
	if !strings.Contains(err.Error(), "line 3") {
		t.Fatalf("error should name the line, got %v", err)
	}
}

func TestParseEmptyOutput(t *testing.T) {
	for _, data := range [][]byte{nil, []byte(""), []byte(" \r\n\t\n")} {
		list, err := parseList(data)
		if err != nil || len(list) != 0 {
			t.Fatalf("parseList(%q) = %v, %v", data, list, err)
		}

		search, err := parseSearch(data)
		if err != nil || len(search) != 0 {
			t.Fatalf("parseSearch(%q) = %v, %v", data, search, err)
		}

		status, err := parseStatus(data)
		if err != nil || len(status) != 0 {
			t.Fatalf("parseStatus(%q) = %v, %v", data, status, err)
		}
	}
}

func TestParseListNoAppsIsEmpty(t *testing.T) {
	got, err := parseList(readFixture(t, "testdata/list_empty.txt"))
	if err != nil {
		t.Fatalf("parse empty list warning: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("empty list warning produced packages: %+v", got)
	}
}

func TestParseStatusNoUpdatesIsEmpty(t *testing.T) {
	cases := []struct {
		name string
		data string
	}{
		{name: "captured bucket warning", data: string(readFixture(t, "testdata/status_empty.txt"))},
		{name: "scoop out of date", data: "WARN  Scoop out of date. Run 'scoop update' to get the latest changes.\r\n"},
		{name: "up to date", data: "Scoop is up to date.\r\nEverything is ok!\r\n"},
		{name: "styled up to date", data: "\x1b[32m✔ Scoop is up to date.\x1b[0m\r\n\x1b[32m✔ Everything is ok!\x1b[0m\r\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseStatus([]byte(tc.data))
			if err != nil {
				t.Fatalf("parse empty status output: %v", err)
			}
			if len(got) != 0 {
				t.Fatalf("empty status output produced packages: %+v", got)
			}
		})
	}
}

func TestManagerEmptyWarningsAreSuccessfulEmptyLoads(t *testing.T) {
	listWarning := readFixture(t, "testdata/list_empty.txt")
	statusWarning := readFixture(t, "testdata/status_empty.txt")

	cases := []struct {
		name string
		run  func(*manager) ([]pkgmgr.Package, error)
		out  []byte
		res  runner.Result
		err  error
	}{
		{
			name: "installed shim exit 0",
			run:  func(m *manager) ([]pkgmgr.Package, error) { return m.Installed(context.Background()) },
			out:  listWarning,
			res:  runner.Result{ExitCode: 0},
		},
		{
			name: "installed direct exit 1",
			run:  func(m *manager) ([]pkgmgr.Package, error) { return m.Installed(context.Background()) },
			out:  listWarning,
			res:  runner.Result{ExitCode: 1},
			err:  fmt.Errorf("run scoop: exit status 1"),
		},
		{
			name: "updates exit 0",
			run:  func(m *manager) ([]pkgmgr.Package, error) { return m.Updates(context.Background()) },
			out:  statusWarning,
			res:  runner.Result{ExitCode: 0},
		},
		{
			name: "updates non-zero exit",
			run:  func(m *manager) ([]pkgmgr.Package, error) { return m.Updates(context.Background()) },
			out:  statusWarning,
			res:  runner.Result{ExitCode: 1},
			err:  fmt.Errorf("run scoop: exit status 1"),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := &manager{
				run: func(_ context.Context, _ runner.Spec, out io.Writer) (runner.Result, error) {
					_, _ = out.Write(tc.out)
					return tc.res, tc.err
				},
				lookPath: runner.LookPath,
			}
			pkgs, err := tc.run(m)
			if err != nil {
				t.Fatalf("empty warning returned error: %v", err)
			}
			if len(pkgs) != 0 {
				t.Fatalf("empty warning produced packages: %+v", pkgs)
			}
		})
	}
}

func TestEmptyWarningsDoNotMaskCancellationOrUnrelatedErrors(t *testing.T) {
	t.Run("cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		warning := readFixture(t, "testdata/list_empty.txt")
		m := &manager{
			run: func(_ context.Context, _ runner.Spec, out io.Writer) (runner.Result, error) {
				_, _ = out.Write(warning)
				return runner.Result{ExitCode: -1}, ctx.Err()
			},
			lookPath: runner.LookPath,
		}
		if _, err := m.Installed(ctx); !errors.Is(err, context.Canceled) {
			t.Fatalf("Installed error = %v, want context.Canceled", err)
		}
	})

	t.Run("unrelated failure", func(t *testing.T) {
		m := &manager{
			run: func(_ context.Context, _ runner.Spec, out io.Writer) (runner.Result, error) {
				_, _ = io.WriteString(out, "something went wrong\r\n")
				return runner.Result{ExitCode: 1}, fmt.Errorf("run scoop: exit status 1")
			},
			lookPath: runner.LookPath,
		}
		if _, err := m.Installed(context.Background()); err == nil {
			t.Fatal("unrecognized command failure should still return an error")
		}
		if _, err := m.Updates(context.Background()); err == nil {
			t.Fatal("unrecognized status failure should still return an error")
		}
	})
}

func TestParseUnrecognizedOutputReturnsError(t *testing.T) {
	cases := []struct {
		name  string
		parse func([]byte) ([]pkgmgr.Package, error)
		data  string
	}{
		{
			name:  "localized list header",
			parse: parseList,
			data:  "Nom Version Source Mis à jour Info\r\n---- ------- ------ ------------ ----\r\n",
		},
		{
			name:  "localized search header",
			parse: parseSearch,
			data:  "Nom Version Source Binaires\r\n---- ------- ------ --------\r\n",
		},
		{
			name:  "localized status header",
			parse: parseStatus,
			data:  "Nom Version installée Version disponible Dépendances Info\r\n",
		},
		{
			name:  "warning without table",
			parse: parseSearch,
			data:  "WARN  No matches found.\r\n",
		},
		{
			name:  "unexpected plain text",
			parse: parseList,
			data:  "something went wrong\r\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pkgs, err := tc.parse([]byte(tc.data))
			if err == nil {
				t.Fatalf("want error for unrecognized output, got rows %+v", pkgs)
			}
			if !strings.Contains(err.Error(), "table header not found") {
				t.Fatalf("error should describe the missing table header, got %v", err)
			}
			if !strings.Contains(err.Error(), "expected columns") {
				t.Fatalf("error should list the expected columns, got %v", err)
			}
		})
	}
}

func FuzzParseTable(f *testing.F) {
	f.Add([]byte(""))
	f.Add(readFixture(f, "testdata/list.txt"))
	f.Add(readFixture(f, "testdata/search.txt"))
	f.Add(readFixture(f, "testdata/search_other_buckets.txt"))
	f.Add(readFixture(f, "testdata/status.txt"))
	f.Add([]byte("Name Version Source\r\n---- ------- ------\r\n7zip 24.09 main\r\n"))

	f.Fuzz(func(t *testing.T, data []byte) {
		check := func(pkgs []pkgmgr.Package, err error) {
			if err != nil {
				return
			}
			for _, pkg := range pkgs {
				if pkg.Source != source {
					t.Fatalf("parsed row has Source %q, want %q", pkg.Source, source)
				}
			}
		}

		list, err := parseList(data)
		check(list, err)
		search, err := parseSearch(data)
		check(search, err)
		status, err := parseStatus(data)
		check(status, err)
	})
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
	if strings.Join(gotSpec.Args, " ") != "list" {
		t.Fatalf("unexpected args: %q", gotSpec.Args)
	}
	if len(pkgs) != 2 || !pkgs[0].Installed {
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
	if strings.Join(gotSpec.Args, " ") != "search git" {
		t.Fatalf("unexpected args: %q", gotSpec.Args)
	}
}

func TestSearchBlankQuerySkipsCLI(t *testing.T) {
	called := false
	m := &manager{
		run: func(context.Context, runner.Spec, io.Writer) (runner.Result, error) {
			called = true
			return runner.Result{ExitCode: 1}, fmt.Errorf("CLI must not run for a blank query")
		},
		lookPath: runner.LookPath,
	}

	for _, query := range []string{"", "   ", "\t\r\n"} {
		pkgs, err := m.Search(context.Background(), query)
		if err != nil {
			t.Fatalf("Search(%q): unexpected error %v", query, err)
		}
		if len(pkgs) != 0 {
			t.Fatalf("Search(%q) returned %d rows, want none", query, len(pkgs))
		}
	}
	if called {
		t.Fatal("Search ran the CLI for a blank query")
	}
}

func TestUpdatesRunsExpectedCommand(t *testing.T) {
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
	if len(pkgs) != 3 {
		t.Fatalf("want 3 outdated packages, got %d", len(pkgs))
	}
}

func TestDetectReportsVersionAndNoAdmin(t *testing.T) {
	version := "Current Scoop version:\r\n" +
		"v0.6.0 - Released at 2026-09-30\r\n\r\n" +
		"'main' bucket:\r\nd75ec9a twitchdownloader-cli: Update to version 1.56.6\r\n"

	m := &manager{
		run: func(_ context.Context, _ runner.Spec, out io.Writer) (runner.Result, error) {
			_, _ = out.Write([]byte(version))
			return runner.Result{ExitCode: 0}, nil
		},
		lookPath: func(string) (string, error) { return `C:\fake\scoop.cmd`, nil },
	}

	info, err := m.Detect(context.Background())
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if info.Version != "0.6.0" {
		t.Fatalf("want version 0.6.0, got %q", info.Version)
	}
	if info.NeedsAdmin {
		t.Fatal("scoop must never require administrator rights")
	}
}
