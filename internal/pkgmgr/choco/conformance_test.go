package choco

import (
	"context"
	"fmt"
	"io"
	"testing"

	"winpack/internal/elevate"
	"winpack/internal/pkgmgr/pkgmgrtest"
	"winpack/internal/runner"
)

func TestConformance(t *testing.T) {
	t.Run("fake CLI", func(t *testing.T) {
		fixtures := map[string][]byte{
			"list":     readFixture(t, "testdata/list.txt"),
			"search":   readFixture(t, "testdata/search.txt"),
			"outdated": readFixture(t, "testdata/outdated.txt"),
		}
		m := &manager{
			lookPath: func(name string) (string, error) {
				if name != "choco" {
					return "", fmt.Errorf("unexpected lookup %q", name)
				}
				return chocoExe, nil
			},
			run: func(_ context.Context, spec runner.Spec, out io.Writer) (runner.Result, error) {
				if len(spec.Args) == 0 {
					return runner.Result{ExitCode: 1}, fmt.Errorf("missing args")
				}
				if spec.Args[0] == "--version" {
					_, _ = io.WriteString(out, "2.4.0\n")
					return runner.Result{}, nil
				}
				data, ok := fixtures[spec.Args[0]]
				if !ok {
					return runner.Result{ExitCode: 1}, fmt.Errorf("unexpected args %q", spec.Args)
				}
				_, _ = out.Write(data)
				return runner.Result{}, nil
			},
			elevate: func(context.Context, elevate.Request, func(string)) (int, error) {
				return 1, fmt.Errorf("writes must not run when CLI is present")
			},
		}
		pkgmgrtest.Run(t, m)
	})

	t.Run("missing CLI", func(t *testing.T) {
		notFound := fmt.Errorf("choco: %w", runner.ErrNotFound)
		m := &manager{
			lookPath: func(string) (string, error) { return "", notFound },
			run: func(context.Context, runner.Spec, io.Writer) (runner.Result, error) {
				return runner.Result{ExitCode: -1}, notFound
			},
			elevate: func(context.Context, elevate.Request, func(string)) (int, error) {
				return 1, fmt.Errorf("elevated helper must not launch when CLI is missing")
			},
		}
		pkgmgrtest.Run(t, m)
	})
}
