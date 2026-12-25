package winget

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"winpack/internal/pkgmgr"
	"winpack/internal/runner"
)

// wingetInternalErrorExit is APPINSTALLER_CLI_ERROR_INTERNAL_ERROR (0x8A150001).
const wingetInternalErrorExit = 0x8A150001

func TestInstalledRetriesTransientInternalError(t *testing.T) {
	list := readFixture(t, "testdata/list.txt")
	base := errors.New("exit status 0x8a150001")
	var calls atomic.Int32

	m := &manager{
		run: func(_ context.Context, _ runner.Spec, out io.Writer) (runner.Result, error) {
			if calls.Add(1) == 1 {
				return runner.Result{ExitCode: wingetInternalErrorExit}, base
			}
			_, _ = out.Write(list)
			return runner.Result{ExitCode: 0}, nil
		},
		lookPath: runner.LookPath,
	}

	pkgs, err := m.Installed(context.Background())
	if err != nil {
		t.Fatalf("installed after transient failure: %v", err)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls = %d, want 2 (one retry)", calls.Load())
	}
	if len(pkgs) == 0 {
		t.Fatal("retry succeeded but returned no packages")
	}
}

func TestInstalledStopsAfterTransientRetriesAndExplainsError(t *testing.T) {
	base := errors.New("exit status 0x8a150001")
	var calls atomic.Int32

	m := &manager{
		run: func(context.Context, runner.Spec, io.Writer) (runner.Result, error) {
			calls.Add(1)
			return runner.Result{ExitCode: wingetInternalErrorExit}, base
		},
		lookPath: runner.LookPath,
	}

	_, err := m.Installed(context.Background())
	if err == nil {
		t.Fatal("persistent transient failure should still fail")
	}
	if calls.Load() != 3 {
		t.Fatalf("calls = %d, want 3 (initial attempt plus two retries)", calls.Load())
	}
	if !strings.Contains(err.Error(), "internal error (0x8A150001)") {
		t.Fatalf("error should explain the winget exit code, got %q", err)
	}
	if strings.Contains(err.Error(), "exit status 0x8a150001") {
		t.Fatalf("error should replace the raw exit status, got %q", err)
	}
	if !errors.Is(err, base) {
		t.Fatalf("error should keep wrapping the runner error, got %v", err)
	}
}

func TestReadDoesNotRetryNonTransientError(t *testing.T) {
	base := errors.New("exit status 1")
	var calls atomic.Int32

	m := &manager{
		run: func(context.Context, runner.Spec, io.Writer) (runner.Result, error) {
			calls.Add(1)
			return runner.Result{ExitCode: 1}, base
		},
		lookPath: runner.LookPath,
	}

	_, err := m.Installed(context.Background())
	if !errors.Is(err, base) {
		t.Fatalf("want wrapped runner error, got %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1", calls.Load())
	}
}

func TestReadStopsRetryingWhenContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	base := errors.New("exit status 0x8a150001")
	var calls atomic.Int32

	m := &manager{
		run: func(context.Context, runner.Spec, io.Writer) (runner.Result, error) {
			calls.Add(1)
			cancel()
			return runner.Result{ExitCode: wingetInternalErrorExit}, base
		},
		lookPath: runner.LookPath,
	}

	_, err := m.Installed(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled read should report context cancellation, got %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1 (no retry after cancellation)", calls.Load())
	}
}

func TestInstallDoesNotRetryTransientInternalError(t *testing.T) {
	base := errors.New("exit status 0x8a150001")
	var calls atomic.Int32

	m := &manager{
		run: func(context.Context, runner.Spec, io.Writer) (runner.Result, error) {
			calls.Add(1)
			return runner.Result{ExitCode: wingetInternalErrorExit}, base
		},
		lookPath: runner.LookPath,
	}

	err := m.Install(context.Background(), pkgmgr.Package{ID: "Git.Git", Source: "winget"}, io.Discard)
	if err == nil {
		t.Fatal("install should fail")
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1 (writes must not be retried)", calls.Load())
	}
	if !strings.Contains(err.Error(), "winget install: internal error (0x8A150001)") {
		t.Fatalf("unexpected install error: %q", err)
	}
	if !errors.Is(err, base) {
		t.Fatalf("error should keep wrapping the runner error, got %v", err)
	}
}

func TestWingetBackedManagersSerializeInvocations(t *testing.T) {
	list := readFixture(t, "testdata/list.txt")
	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	secondStarted := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseFirst) }) }
	t.Cleanup(release)

	first := &manager{
		run: func(_ context.Context, _ runner.Spec, out io.Writer) (runner.Result, error) {
			close(firstStarted)
			<-releaseFirst
			_, _ = out.Write(list)
			return runner.Result{ExitCode: 0}, nil
		},
		lookPath: runner.LookPath,
	}
	second := &manager{
		name: "store",
		feed: "msstore",
		run: func(_ context.Context, _ runner.Spec, out io.Writer) (runner.Result, error) {
			close(secondStarted)
			_, _ = out.Write(list)
			return runner.Result{ExitCode: 0}, nil
		},
		lookPath: runner.LookPath,
	}

	firstDone := make(chan error, 1)
	go func() {
		_, err := first.Installed(context.Background())
		firstDone <- err
	}()
	select {
	case <-firstStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("first invocation did not start")
	}

	secondDone := make(chan error, 1)
	go func() {
		_, err := second.Installed(context.Background())
		secondDone <- err
	}()

	select {
	case <-secondStarted:
		t.Fatal("second winget invocation started while the first was still running")
	case <-time.After(100 * time.Millisecond):
	}

	release()
	for name, done := range map[string]<-chan error{"first": firstDone, "second": secondDone} {
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("%s invocation failed: %v", name, err)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("%s invocation did not finish", name)
		}
	}
}

func TestWingetGateHonoursContextWhileWaiting(t *testing.T) {
	holdStarted := make(chan struct{})
	releaseHold := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseHold) }) }
	t.Cleanup(release)

	holder := &manager{
		run: func(context.Context, runner.Spec, io.Writer) (runner.Result, error) {
			close(holdStarted)
			<-releaseHold
			return runner.Result{ExitCode: 0}, nil
		},
		lookPath: runner.LookPath,
	}
	holderDone := make(chan struct{})
	go func() {
		_, _ = holder.Search(context.Background(), "git")
		close(holderDone)
	}()
	select {
	case <-holdStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("holder invocation did not start")
	}

	ctx, cancel := context.WithCancel(context.Background())
	waiter := &manager{
		run: func(context.Context, runner.Spec, io.Writer) (runner.Result, error) {
			t.Error("waiting invocation must not run after cancellation")
			return runner.Result{ExitCode: 0}, nil
		},
		lookPath: runner.LookPath,
	}

	errCh := make(chan error, 1)
	go func() {
		_, err := waiter.Search(ctx, "git")
		errCh <- err
	}()

	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("waiting call should report context cancellation, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("waiting invocation ignored context cancellation")
	}

	release()
	select {
	case <-holderDone:
	case <-time.After(2 * time.Second):
		t.Fatal("holder did not finish")
	}
}
