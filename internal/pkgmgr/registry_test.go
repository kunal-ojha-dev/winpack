package pkgmgr

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"winpack/internal/runner"
)

type fakeManager struct {
	name string
	info Info
	err  error
}

func (f fakeManager) Name() string                               { return f.name }
func (f fakeManager) Detect(context.Context) (Info, error)       { return f.info, f.err }
func (fakeManager) Installed(context.Context) ([]Package, error) { return nil, nil }
func (fakeManager) Search(context.Context, string) ([]Package, error) {
	return nil, nil
}
func (fakeManager) Updates(context.Context) ([]Package, error)          { return nil, nil }
func (fakeManager) Install(context.Context, Package, io.Writer) error   { return nil }
func (fakeManager) Uninstall(context.Context, Package, io.Writer) error { return nil }
func (fakeManager) Upgrade(context.Context, Package, io.Writer) error   { return nil }

func TestAvailableSkipsUndetectedAndKeepsGoing(t *testing.T) {
	ok := fakeManager{name: "ok", info: Info{Version: "1.0"}}
	missing := fakeManager{name: "missing", err: runner.ErrNotFound}
	broken := fakeManager{name: "broken", err: errors.New("boom")}

	got, errs := availableFrom(context.Background(), []Manager{ok, missing, broken})

	if len(got) != 1 || got[0].Manager.Name() != "ok" {
		t.Fatalf("want only ok, got %+v", got)
	}
	if len(errs) != 1 {
		t.Fatalf("want 1 probe error (broken), got %d: %v", len(errs), errs)
	}
}

func TestAvailableWithNoManagersReturnsEmptyNotError(t *testing.T) {
	got, errs := availableFrom(context.Background(), nil)
	if len(got) != 0 || len(errs) != 0 {
		t.Fatalf("want empty result, got %d managers, %d errors", len(got), len(errs))
	}
}

type blockingDetectManager struct {
	fakeManager
}

func (b blockingDetectManager) Detect(ctx context.Context) (Info, error) {
	<-ctx.Done()
	return Info{}, ctx.Err()
}

func TestAvailableBoundsDetectionTime(t *testing.T) {
	ok := fakeManager{name: "ok", info: Info{Version: "1.0"}}
	hung := blockingDetectManager{fakeManager: fakeManager{name: "hung"}}

	start := time.Now()
	got, errs := availableFromTimeout(context.Background(), []Manager{hung, ok}, 20*time.Millisecond)
	elapsed := time.Since(start)

	if len(got) != 1 || got[0].Manager.Name() != "ok" {
		t.Fatalf("want only ok detected, got %+v", got)
	}
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "hung") {
		t.Fatalf("want a timeout error for hung, got %v", errs)
	}
	if elapsed > time.Second {
		t.Fatalf("detection took %v; timeout was not enforced", elapsed)
	}
}

func TestAvailablePreservesManagerOrder(t *testing.T) {
	managers := []Manager{
		fakeManager{name: "first", info: Info{Version: "1"}},
		fakeManager{name: "second", info: Info{Version: "2"}},
		fakeManager{name: "third", info: Info{Version: "3"}},
	}

	got, errs := availableFrom(context.Background(), managers)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(got) != 3 {
		t.Fatalf("want 3 detected managers, got %d", len(got))
	}
	for i, want := range []string{"first", "second", "third"} {
		if got[i].Manager.Name() != want {
			t.Fatalf("detected[%d] = %q, want %q", i, got[i].Manager.Name(), want)
		}
	}
}
