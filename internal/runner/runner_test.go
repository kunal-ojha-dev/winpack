package runner

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

func TestRunStreamsStdoutAndStderr(t *testing.T) {
	var buf bytes.Buffer
	res, err := Run(context.Background(), Spec{Name: "cmd", Args: []string{"/c", "echo out & echo err 1>&2"}}, &buf)
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("err=%v code=%d", err, res.ExitCode)
	}
	if !strings.Contains(buf.String(), "out") || !strings.Contains(buf.String(), "err") {
		t.Fatalf("missing streams in %q", buf.String())
	}
}

func TestRunReturnsExitCode(t *testing.T) {
	res, err := Run(context.Background(), Spec{Name: "cmd", Args: []string{"/c", "exit 7"}}, io.Discard)
	if err == nil {
		t.Fatal("want error for non-zero exit")
	}
	if res.ExitCode != 7 {
		t.Fatalf("want 7, got %d", res.ExitCode)
	}
}

func TestRunCancelStopsProcess(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := Run(ctx, Spec{Name: "cmd", Args: []string{"/c", "ping -n 10 127.0.0.1 >nul"}}, io.Discard)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want deadline error, got %v", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("process outlived context by %v", time.Since(start))
	}
}

func TestLookPathFindsCmd(t *testing.T) {
	path, err := LookPath("cmd")
	if err != nil {
		t.Fatalf("cmd should be on PATH: %v", err)
	}
	if path == "" {
		t.Fatal("want a resolved path")
	}
}

func TestLookPathMissingReturnsErrNotFound(t *testing.T) {
	_, err := LookPath("winpack-definitely-not-on-path-12345")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}
