package scoop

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
	const id = `bucket/My Pkg "x" 日本語`
	pkg := pkgmgr.Package{ID: id, Source: "scoop"}
	ctx := context.Background()

	cases := []struct {
		name string
		run  func(*manager, io.Writer) error
		want []string
	}{
		{
			name: "install",
			run:  func(m *manager, out io.Writer) error { return m.Install(ctx, pkg, out) },
			want: []string{"install", id},
		},
		{
			name: "uninstall",
			run:  func(m *manager, out io.Writer) error { return m.Uninstall(ctx, pkg, out) },
			want: []string{"uninstall", id},
		},
		{
			name: "upgrade",
			run:  func(m *manager, out io.Writer) error { return m.Upgrade(ctx, pkg, out) },
			want: []string{"update", id},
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
			if got.Name != "scoop" {
				t.Fatalf("want scoop executable, got %q", got.Name)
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

	if got.Name != "scoop" || !slices.Equal(got.Args, []string{"update", "*"}) {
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

	err := m.Install(context.Background(), pkgmgr.Package{ID: "jq", Source: "scoop"}, io.Discard)
	if !errors.Is(err, boom) {
		t.Fatalf("want wrapped runner error, got %v", err)
	}
	if !strings.Contains(err.Error(), "scoop") || !strings.Contains(err.Error(), "install") {
		t.Fatalf("error should name the manager and operation: %v", err)
	}
}

func TestWriteNonZeroExitWithoutErrorIsReported(t *testing.T) {
	m := &manager{
		run: func(context.Context, runner.Spec, io.Writer) (runner.Result, error) {
			return runner.Result{ExitCode: 3}, nil
		},
		lookPath: runner.LookPath,
	}

	err := m.Upgrade(context.Background(), pkgmgr.Package{ID: "jq", Source: "scoop"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "exit code 3") {
		t.Fatalf("want exit code error, got %v", err)
	}
}
