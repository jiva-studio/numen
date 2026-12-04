package machineaccess

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// libraries is what the import path of a library of this repository starts with: the modules under libs/
// outside the kernel, which the core is compiled from as much as from its own packages.
const libraries = "github.com/jiva-studio/numen/libs/"

const kernel = "github.com/jiva-studio/numen/libs/core/kernel"

// libraryReach finds the machine package a library package of this repository imports, itself or through
// another library package. It reads the non-test files of each package once.
type libraryReach struct {
	repoRoot string
	reached  map[string]string
}

func newLibraryReach(repoRoot string) *libraryReach {
	return &libraryReach{repoRoot: repoRoot, reached: map[string]string{}}
}

// getMachineImport returns the chain of imports from the library package to a machine package, or "" when
// the package is no library package or reaches none.
func (r *libraryReach) getMachineImport(importPath string) (string, error) {
	if !strings.HasPrefix(importPath, libraries) || importPath == kernel || strings.HasPrefix(importPath, kernel+"/") {
		return "", nil
	}
	if chain, seen := r.reached[importPath]; seen {
		return chain, nil
	}
	r.reached[importPath] = ""
	dir := filepath.Join(r.repoRoot, filepath.FromSlash(strings.TrimPrefix(importPath, "github.com/jiva-studio/numen/")))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, name), nil, parser.ImportsOnly)
		if err != nil {
			return "", err
		}
		for _, spec := range file.Imports {
			to, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return "", err
			}
			if isMachinePackage(to) {
				r.reached[importPath] = to
				return to, nil
			}
			chain, err := r.getMachineImport(to)
			if err != nil {
				return "", err
			}
			if chain != "" {
				r.reached[importPath] = to + " → " + chain
				return r.reached[importPath], nil
			}
		}
	}
	return "", nil
}
