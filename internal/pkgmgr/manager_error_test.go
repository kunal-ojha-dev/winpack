package pkgmgr

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type detectFailFake struct {
	parallelFake
	detectErr error
}

func (f detectFailFake) Detect(context.Context) (Info, error) {
	return Info{}, f.detectErr
}

func TestManagerErrorIdentifiesFailingManager(t *testing.T) {
	boom := errors.New("boom")

	t.Run("loadAll", func(t *testing.T) {
		managers := []Manager{
			parallelFake{name: "winget", err: boom},
			parallelFake{name: "scoop", pkgs: []Package{{Name: "arke", Source: "scoop"}}},
		}

		pkgs, errs := InstalledAll(context.Background(), managers)
		if len(pkgs) != 1 || pkgs[0].Name != "arke" {
			t.Fatalf("unexpected packages: %+v", pkgs)
		}
		if len(errs) != 1 {
			t.Fatalf("want 1 error, got %v", errs)
		}

		var managerErr *ManagerError
		if !errors.As(errs[0], &managerErr) {
			t.Fatalf("error should identify the manager, got %T: %v", errs[0], errs[0])
		}
		if managerErr.Manager != "winget" {
			t.Fatalf("manager = %q, want winget", managerErr.Manager)
		}
		if !errors.Is(errs[0], boom) {
			t.Fatalf("error should unwrap to the manager's error, got %v", errs[0])
		}
		if !strings.HasPrefix(errs[0].Error(), "winget: ") {
			t.Fatalf("error text changed: %q", errs[0].Error())
		}
	})

	t.Run("already prefixed manager error is not doubled", func(t *testing.T) {
		err := &ManagerError{Manager: "scoop", Err: errors.New("scoop: table header not found")}
		if got := err.Error(); got != "scoop: table header not found" {
			t.Fatalf("error text = %q, want single scoop prefix", got)
		}
		if !strings.Contains(err.Error(), "table header not found") {
			t.Fatalf("detail lost: %q", err.Error())
		}
	})

	t.Run("nil cause does not panic", func(t *testing.T) {
		err := &ManagerError{Manager: "choco"}
		if got := err.Error(); got != "choco" {
			t.Fatalf("error text = %q, want choco", got)
		}
		if err.Unwrap() != nil {
			t.Fatalf("nil cause unwrapped to %v", err.Unwrap())
		}
	})

	t.Run("detection", func(t *testing.T) {
		managers := []Manager{
			detectFailFake{parallelFake: parallelFake{name: "winget"}, detectErr: boom},
		}

		_, errs := availableFromTimeout(context.Background(), managers, time.Second)
		if len(errs) != 1 {
			t.Fatalf("want 1 error, got %v", errs)
		}

		var managerErr *ManagerError
		if !errors.As(errs[0], &managerErr) {
			t.Fatalf("error should identify the manager, got %T: %v", errs[0], errs[0])
		}
		if managerErr.Manager != "winget" {
			t.Fatalf("manager = %q, want winget", managerErr.Manager)
		}
		if !errors.Is(errs[0], boom) {
			t.Fatalf("error should unwrap to the manager's error, got %v", errs[0])
		}
	})
}
