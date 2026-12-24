package choco

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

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

func TestParseListLimitOutput(t *testing.T) {
	got, err := parseLimitOutput(readFixture(t, "testdata/list.txt"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("want 3 packages, got %d", len(got))
	}

	first := got[0]
	if first.Name != "7zip" || first.ID != "7zip" || first.Version != "24.09" || first.Source != "choco" {
		t.Fatalf("unexpected package: %+v", first)
	}
}

func TestParseSearch(t *testing.T) {
	got, err := parseLimitOutput(readFixture(t, "testdata/search.txt"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("want 3 results, got %d", len(got))
	}
	if got[1].ID != "7zip.install" {
		t.Fatalf("want 7zip.install, got %q", got[1].ID)
	}
	if got[0].Installed {
		t.Fatal("search results must not be marked installed")
	}
}

func TestParseOutdated(t *testing.T) {
	got, err := parseOutdated(readFixture(t, "testdata/outdated.txt"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("want 3 packages, got %d", len(got))
	}

	first := got[0]
	if first.Version != "24.08" || first.Latest != "24.09" {
		t.Fatalf("unexpected versions: %+v", first)
	}
	if !first.Outdated {
		t.Fatalf("want outdated, got %+v", first)
	}

	last := got[2]
	if last.Name != "vlc" || last.Latest != "3.0.21" {
		t.Fatalf("unexpected package: %+v", last)
	}
}

func TestParseMalformedReturnsError(t *testing.T) {
	_, err := parseLimitOutput([]byte("7zip|24.09\ngarbage\n"))
	if err == nil {
		t.Fatal("want error for malformed line")
	}
	if !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("error should name the line, got %v", err)
	}
}

func TestParseEmptyOutput(t *testing.T) {
	got, err := parseLimitOutput(nil)
	if err != nil {
		t.Fatalf("empty output should not error: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("want no packages, got %d", len(got))
	}
}

func FuzzParseLimitOutput(f *testing.F) {
	f.Add([]byte(""))
	f.Add(readFixture(f, "testdata/list.txt"))
	f.Add(readFixture(f, "testdata/search.txt"))
	f.Add(readFixture(f, "testdata/outdated.txt"))
	f.Add([]byte("7zip|24.09\r\n"))

	f.Fuzz(func(t *testing.T, data []byte) {
		if pkgs, err := parseLimitOutput(data); err == nil {
			for _, pkg := range pkgs {
				if pkg.Source != source {
					t.Fatalf("parsed row has Source %q, want %q", pkg.Source, source)
				}
			}
		}
		if pkgs, err := parseOutdated(data); err == nil {
			for _, pkg := range pkgs {
				if pkg.Source != source {
					t.Fatalf("parsed outdated row has Source %q, want %q", pkg.Source, source)
				}
			}
		}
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
	if strings.Join(gotSpec.Args, " ") != "list --local-only --limit-output" {
		t.Fatalf("unexpected args: %q", gotSpec.Args)
	}
	if len(pkgs) != 3 || !pkgs[0].Installed {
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
	if strings.Join(gotSpec.Args, " ") != "search git --limit-output" {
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

func TestDetectReportsVersionAndNeedsAdmin(t *testing.T) {
	m := &manager{
		run: func(_ context.Context, _ runner.Spec, out io.Writer) (runner.Result, error) {
			_, _ = out.Write([]byte("2.4.1\n"))
			return runner.Result{ExitCode: 0}, nil
		},
		lookPath: func(string) (string, error) { return `C:\fake\choco.exe`, nil },
	}

	info, err := m.Detect(context.Background())
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if info.Version != "2.4.1" {
		t.Fatalf("want version 2.4.1, got %q", info.Version)
	}
	if !info.NeedsAdmin {
		t.Fatal("chocolatey writes need administrator rights")
	}
}
