package pkgmgr

import (
	"context"
	"io"
)

// Info describes a detected package manager installation.
type Info struct {
	Version    string
	Path       string
	NeedsAdmin bool // writes require administrator rights
}

// Manager is the contract every package manager integration implements.
type Manager interface {
	// Name returns the manager's stable identifier, e.g. "winget".
	Name() string
	// Detect reports whether the manager is installed and usable.
	Detect(ctx context.Context) (Info, error)
	// Installed lists packages the manager currently has installed.
	Installed(ctx context.Context) ([]Package, error)
	// Search finds packages matching query.
	Search(ctx context.Context, query string) ([]Package, error)
	// Updates lists installed packages with a newer version available.
	Updates(ctx context.Context) ([]Package, error)
	// Install installs pkg, streaming progress to out.
	Install(ctx context.Context, pkg Package, out io.Writer) error
	// Uninstall removes pkg, streaming progress to out.
	Uninstall(ctx context.Context, pkg Package, out io.Writer) error
	// Upgrade upgrades pkg, streaming progress to out.
	Upgrade(ctx context.Context, pkg Package, out io.Writer) error
}

// BulkUpgrader is an optional capability for managers that can upgrade every
// outdated package in one command.
type BulkUpgrader interface {
	UpgradeAll(ctx context.Context, out io.Writer) error
}
