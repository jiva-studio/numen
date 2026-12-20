package machine

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/jiva-studio/numen/libs/shared/pathscope"
)

// The names GetStore returns.
const (
	microsoftStore = "microsoft-store"
	snapStore      = "snap"
)

// installation is what GetStore reads. packagePath is the folder of the package whose identity the process
// runs with, empty without one. A process started from a snap or a package inherits its environment or its
// package identity, so a store counts only when the executable lies inside what the store installed.
type installation struct {
	lookupEnv   func(string) (string, bool)
	executable  string
	packagePath string
}

// GetStore returns the store this application was installed from, which updates it: microsoft-store or
// snap, and an empty string for any other installation. No Flatpak remote serves Numen, so a Flatpak is
// never updated by one.
func GetStore() string {
	executable, err := os.Executable()
	if err == nil {
		executable, err = filepath.EvalSymlinks(executable)
	}
	if err != nil {
		executable = ""
	}
	packagePath, err := getPackagePath()
	if err != nil {
		packagePath = ""
	}
	return getInstallationStore(installation{lookupEnv: os.LookupEnv, executable: executable, packagePath: packagePath})
}

func getInstallationStore(in installation) string {
	switch {
	case isInside(in.packagePath, in.executable):
		return microsoftStore
	case isSnapFromStore(in):
		return snapStore
	}
	return ""
}

// isSnapFromStore reports a snap the Snap Store refreshes. snapd gives a snap installed from a file without
// store assertions a revision that starts with "x", and never refreshes it.
func isSnapFromStore(in installation) bool {
	folder, _ := in.lookupEnv("SNAP")
	_, hasName := in.lookupEnv("SNAP_NAME")
	revision, _ := in.lookupEnv("SNAP_REVISION")
	return hasName && revision != "" && !strings.HasPrefix(revision, "x") && isInside(folder, in.executable)
}

func isInside(folder, path string) bool {
	return folder != "" && path != "" && pathscope.IsWithin(folder, path)
}
