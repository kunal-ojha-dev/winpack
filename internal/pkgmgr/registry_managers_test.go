package pkgmgr_test

import (
	"slices"
	"testing"

	"winpack/internal/pkgmgr"
	"winpack/internal/pkgmgr/choco"
	"winpack/internal/pkgmgr/scoop"
	"winpack/internal/pkgmgr/store"
	"winpack/internal/pkgmgr/winget"
)

func TestAllIncludesWiringManagersInOrder(t *testing.T) {
	pkgmgr.Register(winget.New)
	pkgmgr.Register(choco.New)
	pkgmgr.Register(scoop.New)
	pkgmgr.Register(store.New)

	managers := pkgmgr.All()
	got := make([]string, 0, len(managers))
	for _, m := range managers {
		got = append(got, m.Name())
	}

	want := []string{"winget", "choco", "scoop", "store"}
	if !slices.Equal(got, want) {
		t.Fatalf("All() managers = %q, want %q", got, want)
	}
}
