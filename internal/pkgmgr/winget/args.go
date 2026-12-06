package winget

import "winpack/internal/pkgmgr"

// ArgsFor returns the argv for one winget operation. winget writes stay
// per-user in v1, so NeedsAdmin is always false.
func (m *manager) ArgsFor(kind pkgmgr.OpKind, pkg pkgmgr.Package) ([]string, bool) {
	switch kind {
	case pkgmgr.OpInstall:
		src := pkg.Source
		if src == "" {
			src = source
		}
		return []string{
			"install",
			"--id", pkg.ID,
			"-e",
			"--source", src,
			"--accept-package-agreements",
			"--accept-source-agreements",
			"--disable-interactivity",
		}, false

	case pkgmgr.OpUninstall:
		return []string{
			"uninstall",
			"--id", pkg.ID,
			"-e",
			"--disable-interactivity",
		}, false

	case pkgmgr.OpUpgrade:
		return []string{
			"upgrade",
			"--id", pkg.ID,
			"-e",
			"--accept-package-agreements",
			"--accept-source-agreements",
			"--disable-interactivity",
		}, false
	}

	return nil, false
}
