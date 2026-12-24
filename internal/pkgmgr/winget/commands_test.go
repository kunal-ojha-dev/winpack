package winget

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"winpack/internal/pkgmgr"
	"winpack/internal/runner"
)

func TestWriteCommandsUseExpectedSpec(t *testing.T) {
	const id = `My Pkg "x" 日本語`
	pkg := pkgmgr.Package{ID: id, Source: "winget"}
	ctx := context.Background()

	cases := []struct {
		name string
		run  func(*manager, io.Writer) error
		want []string
	}{
		{
			name: "install",
			run:  func(m *manager, out io.Writer) error { return m.Install(ctx, pkg, out) },
			want: []string{
				"install", "--id", id, "-e", "--source", "winget",
				"--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity",
			},
		},
		{
			name: "uninstall",
			run:  func(m *manager, out io.Writer) error { return m.Uninstall(ctx, pkg, out) },
			want: []string{"uninstall", "--id", id, "-e", "--disable-interactivity"},
		},
		{
			name: "upgrade",
			run:  func(m *manager, out io.Writer) error { return m.Upgrade(ctx, pkg, out) },
			want: []string{
				"upgrade", "--id", id, "-e",
				"--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got runner.Spec
			var gotOut io.Writer
			m := &manager{
				run: func(_ context.Context, spec runner.Spec, out io.Writer) (runner.Result, error) {
					got = spec
					gotOut = out
					return runner.Result{ExitCode: 0}, nil
				},
				lookPath: runner.LookPath,
			}

			var buf bytes.Buffer
			if err := tc.run(m, &buf); err != nil {
				t.Fatalf("write: %v", err)
			}
			if got.Name != "winget" {
				t.Fatalf("want winget executable, got %q", got.Name)
			}
			if !slices.Equal(got.Args, tc.want) {
				t.Fatalf("args mismatch:\n got %q\nwant %q", got.Args, tc.want)
			}
			if gotOut != &buf {
				t.Fatal("output was not streamed to the writer passed by the caller")
			}
		})
	}
}

func TestUpgradeAllSpec(t *testing.T) {
	var got runner.Spec
	m := &manager{
		run: func(_ context.Context, spec runner.Spec, _ io.Writer) (runner.Result, error) {
			got = spec
			return runner.Result{ExitCode: 0}, nil
		},
		lookPath: runner.LookPath,
	}

	if err := m.UpgradeAll(context.Background(), io.Discard); err != nil {
		t.Fatalf("upgrade all: %v", err)
	}

	want := []string{
		"upgrade", "--all",
		"--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity",
	}
	if got.Name != "winget" || !slices.Equal(got.Args, want) {
		t.Fatalf("unexpected spec: %+v", got)
	}
}

func TestWritePropagatesRunnerError(t *testing.T) {
	boom := errors.New("exit status 1")
	m := &manager{
		run: func(context.Context, runner.Spec, io.Writer) (runner.Result, error) {
			return runner.Result{ExitCode: 1}, boom
		},
		lookPath: runner.LookPath,
	}

	err := m.Install(context.Background(), pkgmgr.Package{ID: "Git.Git", Source: "winget"}, io.Discard)
	if !errors.Is(err, boom) {
		t.Fatalf("want wrapped runner error, got %v", err)
	}
	if !strings.Contains(err.Error(), "winget") || !strings.Contains(err.Error(), "install") {
		t.Fatalf("error should name the manager and operation: %v", err)
	}
}

func TestWriteNonZeroExitWithoutErrorIsReported(t *testing.T) {
	m := &manager{
		run: func(context.Context, runner.Spec, io.Writer) (runner.Result, error) {
			return runner.Result{ExitCode: 7}, nil
		},
		lookPath: runner.LookPath,
	}

	err := m.Uninstall(context.Background(), pkgmgr.Package{ID: "Git.Git", Source: "winget"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "exit code 7") {
		t.Fatalf("want exit code error, got %v", err)
	}
}
