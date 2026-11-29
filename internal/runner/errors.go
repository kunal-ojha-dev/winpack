// Package runner executes external commands with streaming output and
// cancellation.
package runner

import "errors"

// ErrNotFound reports that an executable could not be located on PATH.
var ErrNotFound = errors.New("executable not found")
