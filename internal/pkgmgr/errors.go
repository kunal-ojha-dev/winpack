package pkgmgr

import "errors"

var (
	// ErrNotSupported reports that a manager cannot perform the requested
	// operation.
	ErrNotSupported = errors.New("operation not supported")
	// ErrNeedsElevation reports that an operation requires administrator
	// rights.
	ErrNeedsElevation = errors.New("operation requires administrator rights")
)

// ManagerError pairs a manager's stable name with an error it returned.
type ManagerError struct {
	Manager string
	Err     error
}

// Error implements error using the same "manager: detail" shape used in logs
// and notices.
func (e *ManagerError) Error() string {
	return e.Manager + ": " + e.Err.Error()
}

// Unwrap exposes the manager's original error for errors.Is and errors.As.
func (e *ManagerError) Unwrap() error { return e.Err }
