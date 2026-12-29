package choco

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"

	"winpack/internal/runner"
)

func TestSearchNoMatchOutputIsEmpty(t *testing.T) {
	cases := []struct {
		name string
		data string
		err  error
	}{
		{name: "zero packages line", data: "0 packages found.\n"},
		{name: "no packages found with exit error", data: "No packages found.\n", err: errors.New("exit status 1")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := &manager{
				run: func(_ context.Context, _ runner.Spec, out io.Writer) (runner.Result, error) {
					_, _ = io.WriteString(out, tc.data)
					code := 0
					if tc.err != nil {
						code = 1
					}
					return runner.Result{ExitCode: code}, tc.err
				},
				lookPath: runner.LookPath,
			}

			pkgs, err := m.Search(context.Background(), "zzzznotapackagezzzz")
			if err != nil {
				t.Fatalf("no-match search should not error: %v", err)
			}
			if len(pkgs) != 0 {
				t.Fatalf("no-match search returned rows: %+v", pkgs)
			}
		})
	}
}

func TestSearchFailureStillErrors(t *testing.T) {
	boom := errors.New("exit status 1")
	m := &manager{
		run: func(_ context.Context, _ runner.Spec, out io.Writer) (runner.Result, error) {
			_, _ = out.Write([]byte("network unavailable\n"))
			return runner.Result{ExitCode: 1}, boom
		},
		lookPath: runner.LookPath,
	}

	_, err := m.Search(context.Background(), "git")
	if !errors.Is(err, boom) {
		t.Fatalf("want wrapped runner error, got %v", err)
	}
}

func TestSearchCancellationIsNotSwallowed(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	m := &manager{
		run: func(_ context.Context, _ runner.Spec, out io.Writer) (runner.Result, error) {
			_, _ = out.Write([]byte("No packages found.\n"))
			return runner.Result{ExitCode: 1}, fmt.Errorf("run choco: %w", context.Canceled)
		},
		lookPath: runner.LookPath,
	}

	_, err := m.Search(ctx, "git")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation must remain an error, got %v", err)
	}
}
