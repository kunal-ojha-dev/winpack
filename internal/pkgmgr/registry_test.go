package pkgmgr

import (
	"context"
	"errors"
	"io"
	"testing"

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
