// Package store finds the store a desktop build was installed from: the Microsoft Store, the Snap Store or
// Flatpak. A build installed from one is updated by it.
package store

import (
	"os"
	"path/filepath"
	"strings"
)

// The names Detect returns.
const (
	microsoftStore = "microsoft-store"
	snap           = "snap"
	flatpak        = "flatpak"
)

// machine is what Detect reads. packagePath is the folder of the package whose identity the process runs
// with, empty without one. A process started from a snap or a package inherits its environment or its
// package identity, so a store counts only when the executable lies inside what the store installed.
type machine struct {
	root        string
	lookupEnv   func(string) (string, bool)
	executable  string
	packagePath string
}

// Detect returns the store this build was installed from, and an empty string for any other installation.
func Detect() string {
	executable, err := os.Executable()
	if err == nil {
		executable, err = filepath.EvalSymlinks(executable)
	}
	if err != nil {
		executable = ""
	}
	return detect(machine{
		root: string(filepath.Separator), lookupEnv: os.LookupEnv,
		executable: executable, packagePath: getPackagePath(),
	})
}

func detect(m machine) string {
	switch {
	case m.packagePath != "" && isWithin(m.executable, m.packagePath):
		return microsoftStore
	case isSnap(m):
		return snap
	case isFile(filepath.Join(m.root, ".flatpak-info")):
		return flatpak
	}
	return ""
}

func isSnap(m machine) bool {
	folder, _ := m.lookupEnv("SNAP")
	_, hasName := m.lookupEnv("SNAP_NAME")
	return folder != "" && hasName && isWithin(m.executable, folder)
}

func isWithin(path, dir string) bool {
	if path == "" {
		return false
	}
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
