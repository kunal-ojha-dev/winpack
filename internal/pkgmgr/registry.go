package pkgmgr

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"winpack/internal/runner"
)

// managerTimeout bounds each manager's read during a fan-out load. A manager
// that misses the deadline reports an error while the other results survive.
const managerTimeout = 90 * time.Second

// detectTimeout bounds each manager's startup probe so one hung CLI cannot
// stall the whole detection pass.
const detectTimeout = 15 * time.Second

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
	return availableFromTimeout(ctx, managers, detectTimeout)
}

// availableFromTimeout probes every manager concurrently, bounds each probe
// with timeout, and reports results in manager order.
func availableFromTimeout(ctx context.Context, managers []Manager, timeout time.Duration) ([]Detected, []error) {
	if len(managers) == 0 {
		return nil, nil
	}

	type probeResult struct {
		detected *Detected
		err      error
	}
	results := make([]probeResult, len(managers))

	group, groupCtx := errgroup.WithContext(ctx)
	for i, manager := range managers {
		i, manager := i, manager
		group.Go(func() error {
			probeCtx, cancel := context.WithTimeout(groupCtx, timeout)
			defer cancel()

			info, err := manager.Detect(probeCtx)
			if err != nil {
				if errors.Is(err, runner.ErrNotFound) {
					return nil
				}
				results[i].err = &ManagerError{Manager: manager.Name(), Err: err}
				return nil
			}
			results[i].detected = &Detected{Manager: manager, Info: info}
			return nil
		})
	}
	// Goroutines never return an error, so Wait only synchronizes completion.
	_ = group.Wait()

	var detected []Detected
	var errs []error
	for _, result := range results {
		if result.detected != nil {
			detected = append(detected, *result.detected)
		}
		if result.err != nil {
			errs = append(errs, result.err)
		}
	}
	return detected, errs
}

// InstalledAll queries every manager in parallel and returns the merged
// packages sorted by Source then Name. A failing or slow manager contributes
// an error while the remaining managers' packages are kept.
func InstalledAll(ctx context.Context, managers []Manager) ([]Package, []error) {
	return installedAll(ctx, managers, managerTimeout)
}

func installedAll(ctx context.Context, managers []Manager, timeout time.Duration) ([]Package, []error) {
	return loadAll(ctx, managers, timeout, func(ctx context.Context, m Manager) ([]Package, error) {
		return m.Installed(ctx)
	})
}

// SearchAll queries every manager in parallel for query and returns the merged
// results sorted by Source then Name, with partial results on failure.
func SearchAll(ctx context.Context, managers []Manager, query string) ([]Package, []error) {
	return loadAll(ctx, managers, managerTimeout, func(ctx context.Context, m Manager) ([]Package, error) {
		return m.Search(ctx, query)
	})
}

// UpdatesAll queries every manager in parallel for outdated packages and
// returns the merged results sorted by Source then Name, with partial results
// on failure.
func UpdatesAll(ctx context.Context, managers []Manager) ([]Package, []error) {
	return loadAll(ctx, managers, managerTimeout, func(ctx context.Context, m Manager) ([]Package, error) {
		return m.Updates(ctx)
	})
}

// loadAll runs load for each manager concurrently, giving each its own timeout
// derived from ctx, then sorts and dedupes the merged packages by Key.
func loadAll(
	ctx context.Context,
	managers []Manager,
	timeout time.Duration,
	load func(context.Context, Manager) ([]Package, error),
) ([]Package, []error) {
	if len(managers) == 0 {
		return []Package{}, nil
	}

	group, groupCtx := errgroup.WithContext(ctx)

	var mu sync.Mutex
	packages := make([]Package, 0)
	var errs []error

	for _, manager := range managers {
		manager := manager
		group.Go(func() error {
			managerCtx, cancel := context.WithTimeout(groupCtx, timeout)
			defer cancel()

			pkgs, err := load(managerCtx, manager)

			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs = append(errs, &ManagerError{Manager: manager.Name(), Err: err})
				return nil
			}
			packages = append(packages, pkgs...)
			return nil
		})
	}

	// Goroutines never return an error, so Wait only synchronizes completion.
	_ = group.Wait()

	packages = sortAndDedupe(packages)
	sort.SliceStable(errs, func(i, j int) bool {
		return errs[i].Error() < errs[j].Error()
	})
	return packages, errs
}

// sortAndDedupe orders packages by Source then Name and drops duplicate Keys,
// keeping the first after sorting so the result is deterministic.
func sortAndDedupe(pkgs []Package) []Package {
	sort.SliceStable(pkgs, func(i, j int) bool {
		if pkgs[i].Source != pkgs[j].Source {
			return pkgs[i].Source < pkgs[j].Source
		}
		if pkgs[i].Name != pkgs[j].Name {
			return pkgs[i].Name < pkgs[j].Name
		}
		if pkgs[i].ID != pkgs[j].ID {
			return pkgs[i].ID < pkgs[j].ID
		}
		if pkgs[i].Version != pkgs[j].Version {
			return pkgs[i].Version < pkgs[j].Version
		}
		return pkgs[i].Latest < pkgs[j].Latest
	})

	out := make([]Package, 0, len(pkgs))
	seen := make(map[string]struct{}, len(pkgs))
	for _, pkg := range pkgs {
		key := pkg.Key()
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, pkg)
	}
	return out
}
