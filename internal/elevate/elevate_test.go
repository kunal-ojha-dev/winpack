package elevate

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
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

func TestLauncherUsesRunAsAndBypass(t *testing.T) {
	got := launcherScript(`C:\Temp\with space\helper.ps1`)
	for _, want := range []string{
		"Start-Process",
		"-Verb RunAs",
		"-Wait",
		"-NoProfile",
		"-ExecutionPolicy Bypass",
		`-File "C:\Temp\with space\helper.ps1"`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("launcher missing %q:\n%s", want, got)
		}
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
	req := Request{ExitPath: filepath.Join(t.TempDir(), "exit.txt")}

	code, err := finishRun(req, errors.New("exit status 1"))
	if !errors.Is(err, ErrElevationCancelled) {
		t.Fatalf("want ErrElevationCancelled, got %v", err)
	}
	if code != -1 {
		t.Fatalf("want code -1, got %d", code)
	}
}

func TestFinishRunReadsExitCode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "exit.txt")
	if err := os.WriteFile(path, []byte("7"), 0o600); err != nil {
		t.Fatalf("write exit file: %v", err)
	}

	code, err := finishRun(Request{ExitPath: path}, nil)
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
