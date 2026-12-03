// Package scancomplete is the check `go/scan-complete`.
package scancomplete

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

func listLayerGroups() []string {
	return []string{"domain", "port", "usecase", "adapter", "internal/adapter", "internal/adapterlib", "internal/testsupport", "container"}
}

func getLayerGroup(rel string) (group string, ok bool) {
	var found []string
	for _, one := range listLayerGroups() {
		if load.IsWithin(rel, one) {
			found = append(found, one)
		}
	}
	if load.IsHelper(rel) {
		found = append(found, rel)
	}
	found = slices.Compact(found)
	if len(found) != 1 {
		return strings.Join(found, "+"), false
	}
	return found[0], true
}

func listProductionDirs(root string) ([]string, error) {
	withSource := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == "testdata" || entry.Name() == "node_modules" {
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			rel, relErr := filepath.Rel(root, filepath.Dir(path))
			if relErr != nil {
				return relErr
			}
			withSource[filepath.ToSlash(rel)] = true
		}
		return nil
	})
	if err == nil && len(withSource) == 0 {
		err = fmt.Errorf("no Go package under %s: the walk checks nothing", root)
	}
	dirs := make([]string, 0, len(withSource))
	for dir := range withSource {
		dirs = append(dirs, dir)
	}
	slices.Sort(dirs)
	return dirs, err
}

func getUnplacedPackages(dirs []string) []string {
	var found []string
	for _, dir := range dirs {
		if group, ok := getLayerGroup(dir); !ok {
			found = append(found, dir+" is in "+strconv.Quote(group)+" groups, want exactly one")
		}
	}
	return found
}

func getUseCaseImports(pkgs []*packages.Package, corePath string) (imports map[string][]string, read int) {
	imports = map[string][]string{}
	for _, pkg := range pkgs {
		rel := strings.TrimPrefix(strings.TrimPrefix(pkg.PkgPath, corePath), "/")
		if !load.IsWithin(rel, "usecase") {
			continue
		}
		read++
		for path := range pkg.Imports {
			if load.IsWithin(path, corePath) {
				target := strings.TrimPrefix(strings.TrimPrefix(path, corePath), "/")
				imports[rel] = append(imports[rel], target)
			}
		}
	}
	return imports, read
}

func getBadUseCaseImports(imports map[string][]string) []string {
	var found []string
	for from, targets := range imports {
		for _, target := range targets {
			group, _ := getLayerGroup(target)
			if load.IsHelper(target) {
				continue
			}
			if group != "domain" && group != "port" && group != "usecase" {
				found = append(found, from+" imports "+target+" ("+group+"): a use case imports the domain, ports and its own helpers")
			}
		}
	}
	slices.Sort(found)
	return found
}

func checkUseCasesImportOnlyDomainAndPorts(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	imports, read := getUseCaseImports(load.GetModulePackages(t, workspace, "libs/core/kernel"), load.CoreImportPath)
	for _, one := range getBadUseCaseImports(imports) {
		t.Error(one)
	}
	if read == 0 {
		t.Fatal("no use case package read: the rule is checked against nothing")
	}
}

// A pure helper package is a leaf: it imports no port, no use case and no technology package, and exports no type
// whose methods change its state. A helper that does is an adapter or a use case under a helper's name.
// A package of internal/testsupport may hold state and import ports, since its fakes implement them; it imports
// no use case and reaches no technology. A package of internal/adapterlib is the technology code several adapters
// share: it may hold state and reach technology, and imports no port, no use case and no adapter.
func Check(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	t.Run("UseCasesImportOnlyDomainAndPorts", func(t *testing.T) {
		checkUseCasesImportOnlyDomainAndPorts(t, workspace)
	})
	t.Run("HelperPackagesImportNothingAndKeepNoState", func(t *testing.T) {
		checkHelperPackagesImportNothingAndKeepNoState(t, workspace)
	})
}

func checkHelperPackagesImportNothingAndKeepNoState(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	pkgs := load.GetModulePackages(t, workspace, "libs/core/kernel")
	found, read := getHelperFindings(pkgs, load.CoreImportPath)
	for _, one := range found {
		t.Error(one)
	}
	if read == 0 {
		t.Fatal("no helper package read: the rule is checked against nothing")
	}
}
