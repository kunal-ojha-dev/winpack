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
		{name: "zero packages fixture", data: string(readFixture(t, "testdata/search_no_match.txt"))},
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

func TestNoMatchOutputRequiresZeroOrNoCount(t *testing.T) {
	cases := []struct {
		name string
		data string
		want bool
	}{
		{name: "zero", data: "0 packages found.\n", want: true},
		{name: "no", data: "No packages found.\n", want: true},
		{name: "with banner", data: "Chocolatey v2.8.0\n0 packages found.\n", want: true},
		{name: "ten", data: "10 packages found.\n", want: false},
		{name: "twenty", data: "20 packages found.\n", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isNoMatchOutput([]byte(tc.data)); got != tc.want {
				t.Fatalf("isNoMatchOutput(%q) = %v, want %v", tc.data, got, tc.want)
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
