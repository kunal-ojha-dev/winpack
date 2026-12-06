package scoop

import "winpack/internal/pkgmgr"

// ArgsFor returns the argv for one Scoop operation. Scoop installs per-user
// and its write subcommands expose no prompt-suppressing flag, so NeedsAdmin
// is always false.
func (m *manager) ArgsFor(kind pkgmgr.OpKind, pkg pkgmgr.Package) ([]string, bool) {
	switch kind {
	case pkgmgr.OpInstall:
		return []string{"install", pkg.ID}, false
	case pkgmgr.OpUninstall:
		return []string{"uninstall", pkg.ID}, false
	case pkgmgr.OpUpgrade:
		return []string{"update", pkg.ID}, false
	}

	return nil, false
}
