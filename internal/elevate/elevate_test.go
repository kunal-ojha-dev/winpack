package elevate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestScriptQuotesArguments(t *testing.T) {
	req := Request{
		File:     `C:\Program Files\Chocolatey\choco.exe`,
		Args:     []string{"install", "my package", "it's", `say "hi"`},
		LogPath:  `C:\Temp\winpack log.txt`,
		ExitPath: `C:\Temp\winpack exit.txt`,
	}

	script := req.Script()

	for _, want := range []string{
		`& 'C:\Program Files\Chocolatey\choco.exe' 'install' 'my package' 'it''s' 'say "hi"'`,
		`'C:\Temp\winpack log.txt'`,
		`'C:\Temp\winpack exit.txt'`,
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("script missing %q:\n%s", want, script)
		}
	}
	if strings.Contains(script, "my package\n") || strings.Contains(script, "my\npackage") {
		t.Fatalf("argument containing a space was split:\n%s", script)
	}
}

func TestScriptWritesExitCodeFile(t *testing.T) {
	req := Request{
		File:     `C:\Tools\choco.exe`,
		Args:     []string{"upgrade", "all", "-y"},
		LogPath:  `C:\Temp\log.txt`,
		ExitPath: `C:\Temp\exit.txt`,
	}

	script := req.Script()

	for _, want := range []string{
		"$ErrorActionPreference = 'Continue'",
		"$LASTEXITCODE",
		"Set-Content",
		"-LiteralPath 'C:\\Temp\\exit.txt'",
		"-Encoding ASCII",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("script missing %q:\n%s", want, script)
		}
	}
}

func TestLauncherUsesRunAsAndRecordsFailures(t *testing.T) {
	got := launcherScript(
		`C:\Temp\with space\helper.ps1`,
		`C:\Temp\started.txt`,
		`C:\Temp\launcher-error.txt`,
		`C:\Temp\declined.txt`,
	)
	for _, want := range []string{
		"Start-Process",
		"-Verb RunAs",
		"-PassThru",
		"-NoProfile",
		"-ExecutionPolicy Bypass",
		`-File "C:\Temp\with space\helper.ps1"`,
		"WaitForExit",
		`Set-Content -LiteralPath 'C:\Temp\started.txt'`,
		`Set-Content -LiteralPath 'C:\Temp\launcher-error.txt'`,
		`Set-Content -LiteralPath 'C:\Temp\declined.txt'`,
		"NativeErrorCode",
		"1223",
		"HResult",
		"-2147023673",
		"catch",
		"exit 2",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("launcher missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, " -Wait") {
		t.Fatalf("launcher should wait on the process object, not Start-Process -Wait:\n%s", got)
	}
}

func TestHelperScriptWatchesCancelAndKillsChildTree(t *testing.T) {
	got := helperScript(
		`C:\Temp\runner.ps1`,
		`C:\Temp\cancel.txt`,
	)
	for _, want := range []string{
		`Test-Path -LiteralPath 'C:\Temp\cancel.txt'`,
		"Start-Process",
		"-PassThru",
		"taskkill.exe /PID $runner.Id /T /F",
		`-File "C:\Temp\runner.ps1"`,
		"exit $runner.ExitCode",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("helper missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "done.txt") {
		t.Fatalf("helper should not write an unread completion marker:\n%s", got)
	}
}

func TestTailReadsAppendedLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log.txt")
	var got []string
	tail := &logTailer{
		path:   path,
		onLine: func(line string) { got = append(got, line) },
	}

	// Missing file before the helper starts is not an error.
	if err := tail.poll(); err != nil {
		t.Fatalf("poll before create: %v", err)
	}

	appendBytes := func(s string) {
		t.Helper()
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			t.Fatalf("open log: %v", err)
		}
		if _, err := f.WriteString(s); err != nil {
			t.Fatalf("write log: %v", err)
		}
		if err := f.Close(); err != nil {
			t.Fatalf("close log: %v", err)
		}
		if err := tail.poll(); err != nil {
			t.Fatalf("poll: %v", err)
		}
	}

	appendBytes("\xef\xbb\xbffirst line\r\nsec")
	appendBytes("ond line\nthird")
	appendBytes(" line\n")

	if len(got) != 3 {
		t.Fatalf("want 3 ordered lines, got %q", got)
	}
	for i, want := range []string{"first line", "second line", "third line"} {
		if got[i] != want {
			t.Fatalf("line %d: want %q, got %q", i, want, got[i])
		}
	}
}

func TestTailFlushesPartialLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log.txt")
	if err := os.WriteFile(path, []byte("no newline"), 0o600); err != nil {
		t.Fatalf("write log: %v", err)
	}

	var got []string
	tail := &logTailer{path: path, onLine: func(line string) { got = append(got, line) }}
	if err := tail.poll(); err != nil {
		t.Fatalf("poll: %v", err)
	}
	tail.flush()

	if len(got) != 1 || got[0] != "no newline" {
		t.Fatalf("want flushed partial line, got %q", got)
	}
}

func TestMissingExitFileMeansCancelled(t *testing.T) {
	dir := t.TempDir()
	startedPath := filepath.Join(dir, startedFile)
	if err := os.WriteFile(startedPath, []byte("123"), 0o600); err != nil {
		t.Fatalf("write started file: %v", err)
	}
	req := Request{ExitPath: filepath.Join(dir, "exit.txt")}

	code, err := finishRun(req, errors.New("exit status 1"),
		filepath.Join(dir, errorFile), filepath.Join(dir, declinedFile), startedPath)
	if !errors.Is(err, ErrElevationCancelled) {
		t.Fatalf("want ErrElevationCancelled, got %v", err)
	}
	if code != -1 {
		t.Fatalf("want code -1, got %d", code)
	}
}

func TestUACDeclineMarkerMapsToCancelled(t *testing.T) {
	dir := t.TempDir()
	declinedPath := filepath.Join(dir, declinedFile)
	if err := os.WriteFile(declinedPath, []byte("uac-declined\r\n"), 0o600); err != nil {
		t.Fatalf("write declined marker: %v", err)
	}

	code, err := finishRun(
		Request{ExitPath: filepath.Join(dir, "exit.txt")},
		errors.New("exit status 2"),
		filepath.Join(dir, errorFile),
		declinedPath,
		filepath.Join(dir, startedFile),
	)
	if !errors.Is(err, ErrElevationCancelled) {
		t.Fatalf("UAC decline must map to ErrElevationCancelled, got %v", err)
	}
	if code != -1 {
		t.Fatalf("want code -1, got %d", code)
	}
}

func TestLauncherFailureIsNotReportedAsCancelled(t *testing.T) {
	dir := t.TempDir()
	errorPath := filepath.Join(dir, errorFile)
	if err := os.WriteFile(errorPath, []byte("Access is denied.\r\n"), 0o600); err != nil {
		t.Fatalf("write error file: %v", err)
	}

	code, err := finishRun(
		Request{ExitPath: filepath.Join(dir, "exit.txt")},
		errors.New("exit status 2"),
		errorPath,
		filepath.Join(dir, declinedFile),
		filepath.Join(dir, startedFile),
	)
	if code != -1 {
		t.Fatalf("want code -1, got %d", code)
	}
	if err == nil || errors.Is(err, ErrElevationCancelled) {
		t.Fatalf("launcher failure must not map to cancellation, got %v", err)
	}
	if !strings.Contains(err.Error(), "Access is denied.") {
		t.Fatalf("launcher error lost its message: %v", err)
	}
}

func TestLauncherExitBeforeHelperIsNotCancelled(t *testing.T) {
	dir := t.TempDir()
	code, err := finishRun(
		Request{ExitPath: filepath.Join(dir, "exit.txt")},
		errors.New("exit status 1"),
		filepath.Join(dir, errorFile),
		filepath.Join(dir, declinedFile),
		filepath.Join(dir, startedFile),
	)
	if code != -1 {
		t.Fatalf("want code -1, got %d", code)
	}
	if err == nil || errors.Is(err, ErrElevationCancelled) {
		t.Fatalf("launcher exit before helper must not map to cancellation, got %v", err)
	}
	if !strings.Contains(err.Error(), "launcher exited before starting helper") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestFinishRunReadsExitCode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "exit.txt")
	if err := os.WriteFile(path, []byte("7"), 0o600); err != nil {
		t.Fatalf("write exit file: %v", err)
	}

	code, err := finishRun(Request{ExitPath: path}, nil, "", "", "")
	if err != nil {
		t.Fatalf("finishRun: %v", err)
	}
	if code != 7 {
		t.Fatalf("want exit code 7, got %d", code)
	}
}

func TestPollInterval(t *testing.T) {
	if pollInterval != 100*time.Millisecond {
		t.Fatalf("want 100ms tail polling, got %v", pollInterval)
	}
}

// fakeProcess blocks Wait until exit or Kill, letting tests observe whether
// Run waited before returning or cleaning up.
type fakeProcess struct {
	exitCh   chan struct{}
	once     sync.Once
	waitDone chan struct{}
	waitOnce sync.Once
	killed   atomic.Bool
	waitErr  error
}

func newFakeProcess() *fakeProcess {
	return &fakeProcess{exitCh: make(chan struct{}), waitDone: make(chan struct{})}
}

func (p *fakeProcess) exit() {
	p.once.Do(func() { close(p.exitCh) })
}

func (p *fakeProcess) Wait() error {
	<-p.exitCh
	p.waitOnce.Do(func() { close(p.waitDone) })
	return p.waitErr
}

func (p *fakeProcess) Kill() error {
	p.killed.Store(true)
	p.exit()
	return nil
}

// waitForFile polls path until it exists or two seconds pass. It is safe to
// call from the fake launcher goroutine: no *testing.T calls are made there.
func waitForFile(path string) bool {
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return false
}

func TestRunCancelSignalsHelperAndWaitsBeforeCleanup(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var (
		proc *fakeProcess
		dir  string
	)

	cfg := runConfig{
		grace: time.Second,
		launch: func(launcherPath string) (process, error) {
			dir = filepath.Dir(launcherPath)
			proc = newFakeProcess()
			go func() {
				if waitForFile(filepath.Join(dir, cancelFile)) {
					proc.exit()
				}
			}()
			cancel()
			return proc, nil
		},
	}

	code, err := run(ctx, Request{
		File:     `C:\Tools\choco.exe`,
		Args:     []string{"install", "git"},
		LogPath:  filepath.Join(t.TempDir(), "choco.log"),
		ExitPath: filepath.Join(t.TempDir(), "choco.exit"),
	}, nil, cfg)

	if code != -1 || !errors.Is(err, context.Canceled) {
		t.Fatalf("run = (%d, %v), want (-1, context.Canceled)", code, err)
	}
	select {
	case <-proc.waitDone:
	default:
		t.Fatal("Run returned before the launcher process was waited on")
	}
	if proc.killed.Load() {
		t.Fatal("launcher was killed before the grace period elapsed")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("temp dir %q was not cleaned up: %v", dir, err)
	}
}

func TestRunCancelKillsUnresponsiveLauncher(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var proc *fakeProcess

	cfg := runConfig{
		grace: 20 * time.Millisecond,
		launch: func(string) (process, error) {
			proc = newFakeProcess()
			cancel()
			return proc, nil
		},
	}

	code, err := run(ctx, Request{
		LogPath:  filepath.Join(t.TempDir(), "choco.log"),
		ExitPath: filepath.Join(t.TempDir(), "choco.exit"),
	}, nil, cfg)

	if code != -1 || !errors.Is(err, context.Canceled) {
		t.Fatalf("run = (%d, %v), want (-1, context.Canceled)", code, err)
	}
	if !proc.killed.Load() {
		t.Fatal("unresponsive launcher was not killed after the grace period")
	}
	select {
	case <-proc.waitDone:
	default:
		t.Fatal("launcher was not reaped after Kill")
	}
}

func TestRunPollErrorStopsLauncherBeforeCleanup(t *testing.T) {
	// A non-empty directory at LogPath survives Run's stale-file removal and
	// makes the tailer fail to read; Run must cancel the process and wait for
	// it instead of returning early and leaking it.
	logPath := t.TempDir()
	if err := os.WriteFile(filepath.Join(logPath, "keep"), []byte("x"), 0o600); err != nil {
		t.Fatalf("seed log directory: %v", err)
	}
	var (
		proc *fakeProcess
		dir  string
	)

	cfg := runConfig{
		grace: time.Second,
		launch: func(launcherPath string) (process, error) {
			dir = filepath.Dir(launcherPath)
			proc = newFakeProcess()
			go func() {
				if waitForFile(filepath.Join(dir, cancelFile)) {
					proc.exit()
				}
			}()
			return proc, nil
		},
	}

	code, err := run(context.Background(), Request{
		LogPath:  logPath,
		ExitPath: filepath.Join(t.TempDir(), "choco.exit"),
	}, nil, cfg)

	if code != -1 || err == nil || !strings.Contains(err.Error(), "read log") {
		t.Fatalf("run = (%d, %v), want read log error", code, err)
	}
	select {
	case <-proc.waitDone:
	default:
		t.Fatal("Run returned before the launcher process was waited on")
	}
	if proc.killed.Load() {
		t.Fatal("launcher was killed even though it stopped after the cancel marker")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("temp dir %q was not cleaned up: %v", dir, err)
	}
}

func TestRunCompletesAndForwardsLog(t *testing.T) {
	exitPath := filepath.Join(t.TempDir(), "choco.exit")
	logPath := filepath.Join(t.TempDir(), "choco.log")
	var (
		proc *fakeProcess
		dir  string
	)

	cfg := runConfig{
		grace: time.Second,
		launch: func(launcherPath string) (process, error) {
			dir = filepath.Dir(launcherPath)
			proc = newFakeProcess()
			if err := os.WriteFile(logPath, []byte("first\r\nsecond\n"), 0o600); err != nil {
				return nil, err
			}
			if err := os.WriteFile(exitPath, []byte("4"), 0o600); err != nil {
				return nil, err
			}
			proc.exit()
			return proc, nil
		},
	}

	var lines []string
	code, err := run(context.Background(), Request{
		File:     `C:\Tools\choco.exe`,
		Args:     []string{"install", "git"},
		LogPath:  logPath,
		ExitPath: exitPath,
	}, func(line string) { lines = append(lines, line) }, cfg)

	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if code != 4 {
		t.Fatalf("code = %d, want 4", code)
	}
	if strings.Join(lines, "|") != "first|second" {
		t.Fatalf("lines = %q, want first|second", lines)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("temp dir %q was not cleaned up: %v", dir, err)
	}
}
