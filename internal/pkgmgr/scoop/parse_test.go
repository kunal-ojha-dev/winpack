package scoop

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"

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
	list, err := parseList(nil)
	if err != nil || len(list) != 0 {
		t.Fatalf("parseList(nil) = %v, %v", list, err)
	}

	search, err := parseSearch(nil)
	if err != nil || len(search) != 0 {
		t.Fatalf("parseSearch(nil) = %v, %v", search, err)
	}

	status, err := parseStatus(nil)
	if err != nil || len(status) != 0 {
		t.Fatalf("parseStatus(nil) = %v, %v", status, err)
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
