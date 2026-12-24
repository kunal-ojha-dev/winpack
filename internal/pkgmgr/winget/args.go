package winget

import "winpack/internal/pkgmgr"

// ArgsFor returns the argv for one winget operation. winget writes stay
// per-user in v1, so NeedsAdmin is always false.
func (m *manager) ArgsFor(kind pkgmgr.OpKind, pkg pkgmgr.Package) ([]string, bool) {
	switch kind {
	case pkgmgr.OpInstall:
		src := m.managerFeed()
		if pkg.Source != "" && pkg.Source != m.managerName() {
			src = pkg.Source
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
		args := []string{
			"upgrade",
			"--id", pkg.ID,
			"-e",
		}
		if m.managerFeed() != source {
			args = append(args, "--source", m.managerFeed())
		}
		return append(args,
			"--accept-package-agreements",
			"--accept-source-agreements",
			"--disable-interactivity",
		), false
	}

	return nil, false
}
