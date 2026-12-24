package pkgmgr

import (
	"strconv"
	"strings"
)

// OpKind identifies a package operation.
type OpKind int

const (
	// OpInstall installs a package.
	OpInstall OpKind = iota
	// OpUninstall removes an installed package.
	OpUninstall
	// OpUpgrade moves an installed package to its newest version.
	OpUpgrade
)

// String returns the verb used on the command line.
func (k OpKind) String() string {
	switch k {
	case OpInstall:
		return "install"
	case OpUninstall:
		return "uninstall"
	case OpUpgrade:
		return "upgrade"
	default:
		return "unknown"
	}
}

// ArgBuilder is the optional capability a manager implements to expose the
// argv for one operation. It never builds a shell string.
type ArgBuilder interface {
	// ArgsFor returns the argv after the manager executable and whether the
	// operation needs administrator rights.
	ArgsFor(kind OpKind, pkg Package) ([]string, bool)
}

// Op is one queued package operation.
type Op struct {
	Kind         OpKind
	Manager      Manager
	Package      Package
	Args         []string
	NeedsAdmin   bool
	UseElevation bool // accepting will launch the elevated helper and show a UAC prompt
}

// Command renders the operation for display only. It is never executed; the
// real operation passes Args to exec.Command as separate elements.
func (o Op) Command() string {
	parts := make([]string, 0, len(o.Args)+1)
	if o.Manager == nil {
		parts = append(parts, "?")
	} else {
		parts = append(parts, o.Manager.Name())
	}

	for _, arg := range o.Args {
		parts = append(parts, quoteArg(arg))
	}

	return strings.Join(parts, " ")
}

// quoteArg makes whitespace and quotes visible in the confirmation text.
func quoteArg(arg string) string {
	if arg == "" || strings.ContainsAny(arg, " \t\r\n\"'") {
		return strconv.Quote(arg)
	}
	return arg
}
