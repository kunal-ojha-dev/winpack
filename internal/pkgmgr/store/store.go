// Package store integrates the Microsoft Store through winget's msstore
// source. It exists as proof that a new manager can reuse an existing
// integration instead of duplicating command builders and parsers.
package store

import (
	"winpack/internal/pkgmgr"
	"winpack/internal/pkgmgr/winget"
)

const (
	// Name is the manager identity and Package.Source tag for Store packages.
	Name = "store"
	// Source is the winget source passed to --source.
	Source = "msstore"
)

// New returns the Microsoft Store manager.
func New() pkgmgr.Manager {
	return newManager(winget.Deps{})
}

func newManager(deps winget.Deps) pkgmgr.Manager {
	return winget.NewWithDeps(Name, Source, deps)
}
