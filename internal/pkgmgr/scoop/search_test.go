package scoop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"

	"winpack/internal/runner"
)

func TestSearchNoMatchesIsEmpty(t *testing.T) {
	output := readFixture(t, "testdata/search_no_results.txt")
	boom := errors.New("exit status 1")
	m := &manager{
		run: func(_ context.Context, _ runner.Spec, out io.Writer) (runner.Result, error) {
			_, _ = out.Write(output)
			return runner.Result{ExitCode: 1}, boom
		},
		lookPath: runner.LookPath,
	}

	pkgs, err := m.Search(context.Background(), "definitely-nonexistent")
	if err != nil {
		t.Fatalf("no-match search should not error: %v", err)
	}
	if len(pkgs) != 0 {
		t.Fatalf("no-match search returned rows: %+v", pkgs)
	}
}

func TestSearchOtherBucketsIsEmpty(t *testing.T) {
	output := readFixture(t, "testdata/search_other_buckets.txt")
	m := &manager{
		run: func(_ context.Context, _ runner.Spec, out io.Writer) (runner.Result, error) {
			_, _ = out.Write(output)
			return runner.Result{ExitCode: 0}, nil
		},
		lookPath: runner.LookPath,
	}

	pkgs, err := m.Search(context.Background(), "obsidian")
	if err != nil {
		t.Fatalf("other-buckets search should not error: %v", err)
	}
	if len(pkgs) != 0 {
		t.Fatalf("other-buckets search returned rows: %+v", pkgs)
	}
}

func TestSearchFailureStillErrors(t *testing.T) {
	boom := errors.New("exit status 1")
	m := &manager{
		run: func(_ context.Context, _ runner.Spec, out io.Writer) (runner.Result, error) {
			_, _ = out.Write([]byte("something went wrong\n"))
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
	output := readFixture(t, "testdata/search_no_results.txt")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	m := &manager{
		run: func(_ context.Context, _ runner.Spec, out io.Writer) (runner.Result, error) {
			_, _ = out.Write(output)
			return runner.Result{ExitCode: 1}, fmt.Errorf("run scoop: %w", context.Canceled)
		},
		lookPath: runner.LookPath,
	}

	_, err := m.Search(ctx, "git")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation must remain an error, got %v", err)
	}
}
