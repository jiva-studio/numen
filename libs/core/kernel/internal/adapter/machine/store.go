package machine

import (
	"os"
	"path/filepath"

	"github.com/jiva-studio/numen/libs/shared/pathscope"
)

// The names GetStore returns.
const (
	microsoftStore = "microsoft-store"
	snapStore      = "snap"
	flatpakStore   = "flatpak"
)

// installation is what GetStore reads. packagePath is the folder of the package whose identity the process
// runs with, empty without one. A process started from a snap or a package inherits its environment or its
// package identity, so a store counts only when the executable lies inside what the store installed.
type installation struct {
	root        string
	lookupEnv   func(string) (string, bool)
	executable  string
	packagePath string
}

// GetStore returns the store this application was installed from, which updates it: microsoft-store, snap
// or flatpak, and an empty string for any other installation.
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
	return getInstallationStore(installation{
		root: string(filepath.Separator), lookupEnv: os.LookupEnv,
		executable: executable, packagePath: packagePath,
	})
}

func getInstallationStore(in installation) string {
	switch {
	case isInside(in.packagePath, in.executable):
		return microsoftStore
	case isSnap(in):
		return snapStore
	case isFile(filepath.Join(in.root, ".flatpak-info")):
		return flatpakStore
	}
	return ""
}

func isSnap(in installation) bool {
	folder, _ := in.lookupEnv("SNAP")
	_, hasName := in.lookupEnv("SNAP_NAME")
	return hasName && isInside(folder, in.executable)
}

func isInside(folder, path string) bool {
	return folder != "" && path != "" && pathscope.IsWithin(folder, path)
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
