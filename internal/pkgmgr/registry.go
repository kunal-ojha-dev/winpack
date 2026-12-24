package pkgmgr

import (
	"context"
	"errors"
	"fmt"

	"winpack/internal/runner"
)

// Detected pairs a manager with the information gathered during detection.
type Detected struct {
	Manager Manager
	Info    Info
}

// constructors holds the manager factories in display order.
var constructors []func() Manager

// Register adds a manager factory to All. Wiring code calls it during startup.
func Register(newManager func() Manager) {
	constructors = append(constructors, newManager)
}

// All returns one instance of every registered manager, in registration order.
// Constructors that return nil or reuse an already-registered manager name are
// skipped so duplicate wiring cannot duplicate UI rows.
func All() []Manager {
	managers := make([]Manager, 0, len(constructors))
	seen := make(map[string]struct{}, len(constructors))
	for _, newManager := range constructors {
		m := newManager()
		if m == nil {
			continue
		}
		name := m.Name()
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		managers = append(managers, m)
	}
	return managers
}

// Available probes every registered manager and returns those that responded.
// A manager missing from PATH is skipped; any other probe failure is returned
// as a non-fatal error so one broken manager cannot hide the others.
func Available(ctx context.Context) ([]Detected, []error) {
	return availableFrom(ctx, All())
}

func availableFrom(ctx context.Context, managers []Manager) ([]Detected, []error) {
	var detected []Detected
	var errs []error

	for _, m := range managers {
		info, err := m.Detect(ctx)
		if err != nil {
			if errors.Is(err, runner.ErrNotFound) {
				continue
			}
			errs = append(errs, fmt.Errorf("%s: %w", m.Name(), err))
			continue
		}
		detected = append(detected, Detected{Manager: m, Info: info})
	}

	return detected, errs
}
