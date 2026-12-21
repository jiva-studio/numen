// Package wiringpackage is the check `go/wiring-package`.
package wiringpackage

import (
	"path/filepath"
	"regexp"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

// compositionRoot matches the packages of an application that compose it: apps/<name>/cmd and
// apps/<name>/app, the same under one product folder (apps/desktop/notes/app), and what lies
// below them.
var compositionRoot = regexp.MustCompile(`^` + regexp.QuoteMeta(load.NumenRoot) + `apps/[^/]+/(?:[^/]+/)?(cmd|app)(/|$)`)

func listDrivenAdapters(pkgs []*packages.Package, root string) map[string]bool {
	ports := load.ListPortInterfaces(pkgs, root)
	driven := map[string]bool{}
	for _, pkg := range pkgs {
		isAdapter := load.IsInLayer(pkg.PkgPath, root, "adapter") || load.IsInLayer(pkg.PkgPath, root, "internal/adapter")
		if isAdapter && load.GetImplementation(pkg, ports).Name != "" {
			driven[pkg.PkgPath] = true
		}
	}
	return driven
}

func isWiring(pkg *packages.Package, root string, driven map[string]bool) bool {
	hasUseCase, hasDriven := false, false
	for path := range pkg.Imports {
		hasUseCase = hasUseCase || load.IsInLayer(path, root, "usecase")
		hasDriven = hasDriven || driven[path]
	}
	return hasUseCase && hasDriven
}

func getWiringPackages(pkgs []*packages.Package, root string, isExempt func(path string) bool) ([]load.Finding, int) {
	driven := listDrivenAdapters(pkgs, root)
	var found []load.Finding
	exempted := 0
	for _, pkg := range pkgs {
		if len(pkg.Syntax) == 0 || !isWiring(pkg, root, driven) {
			continue
		}
		if isExempt(pkg.PkgPath) {
			exempted++
			continue
		}
		found = append(found, load.NewFinding(pkg.Fset, pkg.Syntax[0].Package, pkg.PkgPath))
	}
	return load.SortFindings(found), exempted
}

func isCompositionRoot(path string) bool {
	return load.IsWithin(path, load.CoreImportPath+"/container") || compositionRoot.MatchString(path)
}

// listCheckedModules returns the kernel and every module of the workspace under apps/, by path from the repository
// root.
func listCheckedModules(root string, dirs []string) ([]string, error) {
	modules := []string{"libs/core/kernel"}
	for _, dir := range dirs {
		rel, err := filepath.Rel(root, dir)
		if err != nil {
			return nil, err
		}
		if rel = filepath.ToSlash(rel); load.IsWithin(rel, "apps") {
			modules = append(modules, rel)
		}
	}
	return modules, nil
}

func Check(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	root, err := filepath.Abs(load.RepoRootDir)
	if err != nil {
		t.Fatal(err)
	}
	modules, err := listCheckedModules(root, load.ListWorkspaceModules(t))
	if err != nil {
		t.Fatal(err)
	}
	var pkgs []*packages.Package
	for _, rel := range modules {
		pkgs = append(pkgs, load.GetModulePackages(t, workspace, rel)...)
	}
	found, exempted := getWiringPackages(pkgs, load.CoreImportPath, isCompositionRoot)
	for _, one := range found {
		t.Errorf("%s: %s builds use cases from driven adapters; the wiring is the one package container", one.Position, one.Name)
	}

	// A walk that finds no composition root with the shape checks nothing.
	if exempted == 0 {
		t.Fatal("no composition root has the shape of wiring: the rule is checked against nothing")
	}
}
