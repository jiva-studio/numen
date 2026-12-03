// Package drivingbranches is the check `go/driving-branches`, run on the tree with the planted violations that prove it.
package drivingbranches

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

func getNames(found []load.Finding) []string {
	names := make([]string, len(found))
	for i, one := range found {
		names[i] = one.Name
	}
	slices.Sort(names)
	return names
}

func listTreePackages(t *testing.T) (kernel, plugins []*packages.Package) {
	t.Helper()
	dirs := load.ListPluginModules(t)
	modules := []string{"libs/core/kernel"}
	for _, dir := range dirs {
		modules = append(modules, filepath.Join("plugins", filepath.Base(dir)))
	}
	workspace := load.LoadWorkspace(t, modules...)
	for _, module := range modules {
		pkgs := load.GetModulePackages(t, workspace, module)
		if module == "libs/core/kernel" {
			kernel = pkgs
		} else {
			plugins = append(plugins, pkgs...)
		}
	}
	return kernel, plugins
}

func newTreeScope() load.BranchScope {
	return load.NewBranchScope(load.CoreImportPath, load.PluginsPrefix, strings.TrimSuffix(load.NumenRoot, "/"))
}

// A driving adapter or a wire handler decodes, calls one collaborator and encodes: it holds no branch whose
// body acts on a domain value or a use case result, and it does not sequence two collaborators it holds.
func TestDrivingPathsHoldNoBranchOverDomainData(t *testing.T) {
	if testing.Short() {
		t.Skip("loads and type-checks libs/core/kernel and the plugins")
	}
	kernel, plugins := listTreePackages(t)
	for name, pkgs := range map[string][]*packages.Package{"the kernel": kernel, "the plugins": plugins} {
		found, functions := load.ListBranchesOverData(pkgs, newTreeScope())
		for _, one := range found {
			t.Errorf("%s %s: a driving path holds no branch over domain data", one.Position, one.Name)
		}
		if functions == 0 {
			t.Errorf("%s: no function of a driving path is read: the walk is not reading them", name)
		}
	}
}

func TestDrivingPathsSequenceNoTwoCollaborators(t *testing.T) {
	if testing.Short() {
		t.Skip("loads and type-checks libs/core/kernel and the plugins")
	}
	kernel, plugins := listTreePackages(t)
	for name, pkgs := range map[string][]*packages.Package{"the kernel": kernel, "the plugins": plugins} {
		found, functions := load.ListSequencedCollaborators(pkgs, newTreeScope())
		for _, one := range found {
			t.Errorf("%s %s: a driving path hands the answer of a collaborator to another", one.Position, one.Name)
		}
		if functions == 0 {
			t.Errorf("%s: no method of a driving path is read: the walk is not reading them", name)
		}
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}
