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
