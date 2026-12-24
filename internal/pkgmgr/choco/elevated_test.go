package choco

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"winpack/internal/elevate"
	"winpack/internal/pkgmgr"
	"winpack/internal/runner"
)

const chocoExe = `C:\ProgramData\chocolatey\bin\choco.exe`

type fakeElevate struct {
	called      bool
	req         elevate.Request
	code        int
	err         error
	lines       []string
	logDirAlive bool
	logDir      string
}

func (f *fakeElevate) run(_ context.Context, req elevate.Request, onLine func(string)) (int, error) {
	f.called = true
	f.req = req
	if req.LogPath != "" {
		f.logDir = filepath.Dir(req.LogPath)
		_, err := os.Stat(f.logDir)
		f.logDirAlive = err == nil
	}
	for _, line := range f.lines {
		onLine(line)
	}
	return f.code, f.err
}

func elevatedManager(f *fakeElevate) *manager {
	return &manager{
		run: func(context.Context, runner.Spec, io.Writer) (runner.Result, error) {
			return runner.Result{ExitCode: 0}, nil
		},
		lookPath: func(name string) (string, error) {
			if name != "choco" {
				return "", errors.New("unexpected executable lookup: " + name)
			}
			return chocoExe, nil
		},
		elevate: f.run,
	}
}

func TestWriteMethodsUseElevatedRequest(t *testing.T) {
	cases := []struct {
		name string
		call func(*manager, context.Context, pkgmgr.Package, io.Writer) error
		want []string
	}{
		{
			name: "install",
			call: (*manager).Install,
			want: []string{"install", "git", "-y", "--no-progress"},
		},
		{
			name: "uninstall",
			call: (*manager).Uninstall,
			want: []string{"uninstall", "git", "-y", "--no-progress"},
		},
		{
			name: "upgrade",
			call: (*manager).Upgrade,
			want: []string{"upgrade", "git", "-y", "--no-progress"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeElevate{lines: []string{"Downloading git...", "Done installing git"}}
			m := elevatedManager(fake)
			var out bytes.Buffer

			err := tc.call(m, context.Background(), pkgmgr.Package{ID: "git", Name: "Git"}, &out)
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			if !fake.called {
				t.Fatal("elevated helper was not called")
			}
			if fake.req.File != chocoExe {
				t.Fatalf("request executable = %q, want %q", fake.req.File, chocoExe)
			}
			if strings.Join(fake.req.Args, "\x00") != strings.Join(tc.want, "\x00") {
				t.Fatalf("request args = %q, want %q", fake.req.Args, tc.want)
			}
			if fake.req.LogPath == "" || fake.req.ExitPath == "" {
				t.Fatalf("request missing log/exit paths: %+v", fake.req)
			}
			if fake.req.LogPath == fake.req.ExitPath {
				t.Fatalf("log and exit paths collide: %q", fake.req.LogPath)
			}
			if !fake.logDirAlive {
				t.Fatalf("temp directory missing while helper ran: %q", fake.req.LogPath)
			}
			if got := out.String(); got != "Downloading git...\nDone installing git\n" {
				t.Fatalf("streamed lines = %q", got)
			}
			if _, err := os.Stat(fake.logDir); !os.IsNotExist(err) {
				t.Fatalf("temp directory %q was not cleaned up: %v", fake.logDir, err)
			}
		})
	}
}

func TestUpgradeAllUsesElevatedRequest(t *testing.T) {
	fake := &fakeElevate{lines: []string{"Upgrading all packages"}}
	m := elevatedManager(fake)

	var out bytes.Buffer
	if err := m.UpgradeAll(context.Background(), &out); err != nil {
		t.Fatalf("upgrade all: %v", err)
	}
	if !fake.called {
		t.Fatal("elevated helper was not called")
	}
	want := []string{"upgrade", "all", "-y", "--no-progress"}
	if strings.Join(fake.req.Args, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("request args = %q, want %q", fake.req.Args, want)
	}
	if !strings.Contains(out.String(), "Upgrading all packages") {
		t.Fatalf("helper output did not reach log sink: %q", out.String())
	}
}

func TestElevatedNonZeroExitReportsFailure(t *testing.T) {
	fake := &fakeElevate{code: 5}
	m := elevatedManager(fake)

	err := m.Install(context.Background(), pkgmgr.Package{ID: "git"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "exit code 5") {
		t.Fatalf("want exit code failure, got %v", err)
	}
}

func TestElevationCancelledMapsToSentinel(t *testing.T) {
	fake := &fakeElevate{code: -1, err: elevate.ErrElevationCancelled}
	m := elevatedManager(fake)

	err := m.Install(context.Background(), pkgmgr.Package{ID: "git"}, io.Discard)
	if !errors.Is(err, elevate.ErrElevationCancelled) {
		t.Fatalf("want ErrElevationCancelled, got %v", err)
	}
	if !strings.Contains(err.Error(), "elevation cancelled") {
		t.Fatalf("error should keep the cancellation text, got %q", err.Error())
	}
}

func TestMissingChocoNeverCallsElevation(t *testing.T) {
	fake := &fakeElevate{}
	m := &manager{
		run: func(context.Context, runner.Spec, io.Writer) (runner.Result, error) {
			return runner.Result{ExitCode: 0}, nil
		},
		lookPath: func(string) (string, error) {
			return "", errors.New("choco not found")
		},
		elevate: fake.run,
	}

	err := m.Install(context.Background(), pkgmgr.Package{ID: "git"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "choco not found") {
		t.Fatalf("want missing choco error, got %v", err)
	}
	if fake.called {
		t.Fatal("elevation must not start when the executable is missing")
	}
}
