package runner

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"time"
)

// Spec describes a command to execute.
type Spec struct {
	Name string
	Args []string
	Dir  string
	Env  []string
}

// Result reports how a command finished.
type Result struct {
	ExitCode int
}

// Run executes spec and streams stdout and stderr to out. It returns the exit
// code and an error when the command fails or the context is cancelled.
func Run(ctx context.Context, spec Spec, out io.Writer) (Result, error) {
	cmd := exec.CommandContext(ctx, spec.Name, spec.Args...)
	// Killing only the direct child leaves grandchildren (for example a
	// cmd.exe wrapper's real work) holding the output pipes, so Wait would
	// block until they finish. taskkill /T terminates the whole tree.
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		kill := exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(cmd.Process.Pid))
		if err := kill.Run(); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
	cmd.WaitDelay = 2 * time.Second
	cmd.Dir = spec.Dir
	if len(spec.Env) > 0 {
		cmd.Env = append(cmd.Environ(), spec.Env...)
	}
	cmd.Stdout = out
	cmd.Stderr = out

	err := cmd.Run()

	res := Result{ExitCode: -1}
	if cmd.ProcessState != nil {
		res.ExitCode = cmd.ProcessState.ExitCode()
	}

	if ctxErr := ctx.Err(); ctxErr != nil {
		return res, fmt.Errorf("run %s: %w", spec.Name, ctxErr)
	}
	if err != nil {
		return res, fmt.Errorf("run %s: %w", spec.Name, err)
	}
	return res, nil
}

// LookPath locates name on PATH, returning ErrNotFound when it is absent.
func LookPath(name string) (string, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, ErrNotFound)
	}
	return path, nil
}
