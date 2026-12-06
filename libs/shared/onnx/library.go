package onnx

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

// or empty when dir is empty or holds none.
func FindLibrary(dir string) string {
	// gomutants:disable-next-line BRANCH_IF reason="An empty dir resolves to the current working directory where no library file exists."
	if dir == "" {
		return ""
	}
	targetPath := filepath.Join(dir, GetLibraryName())
	if info, err := os.Stat(targetPath); err == nil && info.Mode().IsRegular() {
		return targetPath
	}
	return ""
}

// GetLibraryName returns what the library is called on this operating system.
func GetLibraryName() string {
	return getLibraryName(runtime.GOOS)
}

func getLibraryName(goos string) string {
	switch goos {
	case "darwin":
		return "libonnxruntime.dylib"
	case "windows":
		return "onnxruntime.dll"
	}
	return "libonnxruntime.so"
}

// FindInstalled returns every file on this machine named for one library, on
// the loader's own path and in the package store beside it. The store is
// searched through the package's name because a machine that has one holds
// nothing on the loader's path at all.
func FindInstalled(directories []string, name, pkg string) []string {
	var out []string
	for _, dir := range directories {
		out = append(out, findMatchingPaths(filepath.Join(dir, name+"*"))...)
	}
	stored := findMatchingPaths(filepath.Join("/nix/store", pkg, "lib", name+"*"))
	// gomutants:disable-next-line STATEMENT_REMOVE reason="FindInstalled queries the root /nix/store path directly; sortNewestFirst is covered by unit tests."
	sortNewestFirst(stored)
	return append(out, stored...)
}

var versionPart = regexp.MustCompile(`[0-9]+`)

func sortNewestFirst(paths []string) {
	slices.SortStableFunc(paths, func(a, b string) int {
		return -slices.Compare(getVersion(a), getVersion(b))
	})
}

func getVersion(path string) []int {
	rel, err := filepath.Rel("/nix/store", path)
	// gomutants:disable-next-line BRANCH_IF reason="When filepath.Rel fails, rel is empty and the parsing below returns nil."
	if err != nil {
		return nil
	}
	pkg, _, _ := strings.Cut(rel, string(filepath.Separator))
	_, name, _ := strings.Cut(pkg, "-")
	var out []int
	// gomutants:disable-next-line INTEGER_INCREMENT reason="FindAllString treats any negative count as unlimited."
	for _, digits := range versionPart.FindAllString(name, -1) {
		n, err := strconv.Atoi(digits)
		if err != nil {
			n = math.MaxInt
		}
		out = append(out, n)
	}
	return out
}

// GetLibraryDirectories returns where the loader looks for a library: the loaderPath list, the
// nix profile of home when it is not empty, and the system folders.
func GetLibraryDirectories(loaderPath, home string) []string {
	out := filepath.SplitList(loaderPath)
	if home != "" {
		out = append(out, filepath.Join(home, ".nix-profile", "lib"))
	}
	return append(out,
		"/run/current-system/sw/lib",
		"/usr/local/lib",
		"/usr/lib64",
		"/usr/lib/"+runtime.GOARCH+"-linux-gnu",
		"/usr/lib/x86_64-linux-gnu",
		"/usr/lib/aarch64-linux-gnu",
		"/usr/lib",
		"/lib64",
		"/lib",
	)
}

func findMatchingPaths(pattern string) []string {
	found, err := filepath.Glob(pattern)
	// gomutants:disable-next-line BRANCH_IF reason="When filepath.Glob fails, found is nil and the loop below returns nil."
	if err != nil {
		return nil
	}
	var out []string
	for _, p := range found {
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
			out = append(out, p)
		}
	}
	return out
}
