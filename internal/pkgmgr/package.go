// Package pkgmgr defines the domain types and contracts shared by every
// package manager integration.
package pkgmgr

// Package describes a package as reported by a package manager.
type Package struct {
	Name      string // display name
	ID        string // manager-native identifier (winget Id, choco/scoop name)
	Version   string // installed or search-result version
	Latest    string // newest known version, empty when unknown
	Source    string // manager name: "winget", "choco", "scoop", "store"
	Installed bool
	Outdated  bool
	Truncated bool // manager shortened a field with an ellipsis
}

// Key returns a stable identity for the package, scoped to its manager.
func (p Package) Key() string {
	return p.Source + "/" + p.ID
}
