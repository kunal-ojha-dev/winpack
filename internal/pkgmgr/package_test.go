package pkgmgr

import (
	"errors"
	"fmt"
	"testing"
)

func TestPackageKeyIsStableAndScoped(t *testing.T) {
	a := Package{ID: "Git.Git", Source: "winget"}
	b := Package{ID: "Git.Git", Source: "winget"}
	c := Package{ID: "Git.Git", Source: "scoop"}

	if a.Key() != b.Key() {
		t.Fatalf("same package produced different keys: %q vs %q", a.Key(), b.Key())
	}
	if a.Key() == c.Key() {
		t.Fatalf("packages from different managers share key %q", a.Key())
	}
}

func TestSentinelsMatchThemselves(t *testing.T) {
	if !errors.Is(fmt.Errorf("wrapped: %w", ErrNeedsElevation), ErrNeedsElevation) {
		t.Fatal("ErrNeedsElevation must survive wrapping")
	}
}
