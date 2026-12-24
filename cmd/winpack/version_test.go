package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestVersionString(t *testing.T) {
	old := version
	t.Cleanup(func() { version = old })

	version = "v9.9.9"
	if got := versionString(); got != "winpack v9.9.9" {
		t.Fatalf("versionString() = %q, want %q", got, "winpack v9.9.9")
	}
}

func TestRunVersionFlag(t *testing.T) {
	old := version
	t.Cleanup(func() { version = old })

	version = "v1.2.3"
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--version"}, &stdout, &stderr); code != 0 {
		t.Fatalf("--version exit code = %d, want 0 (stderr: %s)", code, stderr.String())
	}
	if got := strings.TrimSpace(stdout.String()); got != "winpack v1.2.3" {
		t.Fatalf("--version printed %q, want %q", got, "winpack v1.2.3")
	}
	if stderr.Len() != 0 {
		t.Fatalf("--version wrote to stderr: %q", stderr.String())
	}
}
