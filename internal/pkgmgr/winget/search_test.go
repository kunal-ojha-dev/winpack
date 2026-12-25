package winget

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"

	"winpack/internal/runner"
)

// wingetNoResultsExit is the exit code winget returns when a search matches no
// applications (0x8A150014, APPINSTALLER_CLI_ERROR_NO_APPLICATIONS_FOUND).
const wingetNoResultsExit = 0x8A150014

func TestSearchNoResultsIsEmpty(t *testing.T) {
	output := readFixture(t, "testdata/search_no_results.txt")
	boom := fmt.Errorf("exit status %d", wingetNoResultsExit)
	m := &manager{
		run: func(_ context.Context, _ runner.Spec, out io.Writer) (runner.Result, error) {
			_, _ = out.Write(output)
			return runner.Result{ExitCode: wingetNoResultsExit}, boom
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

func TestSearchNoResultsExitCodeAloneIsEmpty(t *testing.T) {
	boom := errors.New("exit status 0x8a150014")
	m := &manager{
		run: func(context.Context, runner.Spec, io.Writer) (runner.Result, error) {
			return runner.Result{ExitCode: wingetNoResultsExit}, boom
		},
		lookPath: runner.LookPath,
	}

	pkgs, err := m.Search(context.Background(), "definitely-nonexistent")
	if err != nil {
		t.Fatalf("no-match exit code should not error: %v", err)
	}
	if len(pkgs) != 0 {
		t.Fatalf("no-match search returned rows: %+v", pkgs)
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
	output := readFixture(t, "testdata/search_no_results.txt")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	m := &manager{
		run: func(_ context.Context, _ runner.Spec, out io.Writer) (runner.Result, error) {
			_, _ = out.Write(output)
			return runner.Result{ExitCode: wingetNoResultsExit}, fmt.Errorf("run winget: %w", context.Canceled)
		},
		lookPath: runner.LookPath,
	}

	_, err := m.Search(ctx, "git")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation must remain an error, got %v", err)
	}
}
