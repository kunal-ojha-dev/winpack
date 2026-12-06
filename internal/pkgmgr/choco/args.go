package choco

import "winpack/internal/pkgmgr"

// ArgsFor returns the argv for one Chocolatey operation. Every choco write
// changes machine state and therefore requires an elevated helper.
func (m *manager) ArgsFor(kind pkgmgr.OpKind, pkg pkgmgr.Package) ([]string, bool) {
	switch kind {
	case pkgmgr.OpInstall:
		return []string{"install", pkg.ID, "-y", "--no-progress"}, true
	case pkgmgr.OpUninstall:
		return []string{"uninstall", pkg.ID, "-y", "--no-progress"}, true
	case pkgmgr.OpUpgrade:
		return []string{"upgrade", pkg.ID, "-y", "--no-progress"}, true
	}

	return nil, false
}
