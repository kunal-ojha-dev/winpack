//go:build integration

package scoop

import (
	"bytes"
	"context"
	"os"
	"testing"

	"winpack/internal/pkgmgr"
)

// TestIntegrationInstallUninstall drives a real scoop install and uninstall.
// It leaves the machine as it found it.
func TestIntegrationInstallUninstall(t *testing.T) {
	m := New()
	ctx := context.Background()

	pkg := pkgmgr.Package{Name: "jq", ID: "jq", Source: "scoop"}
	if err := m.Install(ctx, pkg, os.Stdout); err != nil {
		t.Fatalf("install jq: %v", err)
	}

	pkgs, err := m.Installed(ctx)
	if err != nil {
		t.Fatalf("list after install: %v", err)
	}
	found := false
	for _, p := range pkgs {
		if p.ID == "jq" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("jq not reported by Installed after installing")
	}

	var out bytes.Buffer
	if err := m.Uninstall(ctx, pkg, &out); err != nil {
		t.Fatalf("uninstall jq: %v", err)
	}

	pkgs, err = m.Installed(ctx)
	if err != nil {
		t.Fatalf("list after uninstall: %v", err)
	}
	for _, p := range pkgs {
		if p.ID == "jq" {
			t.Fatal("jq still reported by Installed after uninstalling")
		}
	}
}
