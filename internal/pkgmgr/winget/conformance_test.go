package winget

import (
	"context"
	"fmt"
	"io"
	"testing"

	"winpack/internal/pkgmgr"
	"winpack/internal/pkgmgr/pkgmgrtest"
	"winpack/internal/runner"
)

func TestConformance(t *testing.T) {
	t.Run("fake CLI", func(t *testing.T) {
		fixtures := map[string][]byte{
			"list":    readFixture(t, "testdata/list.txt"),
			"search":  readFixture(t, "testdata/search.txt"),
			"upgrade": readFixture(t, "testdata/upgrade.txt"),
		}
		m := &manager{
			lookPath: func(name string) (string, error) {
				if name != "winget" {
					return "", fmt.Errorf("unexpected lookup %q", name)
				}
				return `C:\winget.exe`, nil
			},
			run: func(_ context.Context, spec runner.Spec, out io.Writer) (runner.Result, error) {
				if len(spec.Args) == 0 {
					return runner.Result{ExitCode: 1}, fmt.Errorf("missing args")
				}
				switch spec.Args[0] {
				case "--version":
					_, _ = io.WriteString(out, "v1.9.0\n")
					return runner.Result{}, nil
				default:
					data, ok := fixtures[spec.Args[0]]
					if !ok {
						return runner.Result{ExitCode: 1}, fmt.Errorf("unexpected args %q", spec.Args)
					}
					_, _ = out.Write(data)
					return runner.Result{}, nil
				}
			},
		}
		pkgmgrtest.Run(t, m)
	})

	t.Run("missing CLI", func(t *testing.T) {
		notFound := fmt.Errorf("winget: %w", runner.ErrNotFound)
		m := &manager{
			lookPath: func(string) (string, error) { return "", notFound },
			run: func(context.Context, runner.Spec, io.Writer) (runner.Result, error) {
				return runner.Result{ExitCode: -1}, notFound
			},
		}
		pkgmgrtest.Run(t, m)
	})
}

var _ pkgmgr.Manager = (*manager)(nil)
