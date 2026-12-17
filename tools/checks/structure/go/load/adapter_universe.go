package load

import (
	"go/types"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

// AdapterRole is what the structure of one adapter package shows it to be.
type AdapterRole struct {
	PkgPath   string
	DrivingBy Finding
	DrivenBy  Finding
}

func (r AdapterRole) IsDriving() bool { return r.DrivingBy.Name != "" }

func (r AdapterRole) IsDriven() bool { return r.DrivenBy.Name != "" }

// ListAdapterRoles reads each adapter as driving when it references a use case that is not a port, and as
// driven when a type of it implements a port.
func ListAdapterRoles(adapters, core []*packages.Package, root string) []AdapterRole {
	ports := ListPortInterfaces(core, root)
	isUseCase := func(object types.Object) bool {
		return IsInLayer(object.Pkg().Path(), root, "usecase") && !IsPortType(object, ports)
	}
	roles := make([]AdapterRole, 0, len(adapters))
	for _, pkg := range adapters {
		role := AdapterRole{PkgPath: pkg.PkgPath, DrivingBy: Finding{Position: "", Name: ""}, DrivenBy: GetImplementation(pkg, ports)}
		if uses := ListReferences(pkg, isUseCase, GetDeclaredObject); len(uses) > 0 {
			role.DrivingBy = uses[0]
		}
		roles = append(roles, role)
	}
	slices.SortFunc(roles, func(a, b AdapterRole) int { return strings.Compare(a.PkgPath, b.PkgPath) })
	return roles
}

// LoadAdapterUniverse loads the packages of the core, of apps/desktop and of apps/cli with their syntax, without tests.
func LoadAdapterUniverse(t *testing.T) (adapters, core []*packages.Package) {
	t.Helper()
	config := NewTypedConfig(RepoRootDir, nil)
	config.Tests = false
	pkgs, err := packages.Load(config, CoreImportPath+"/...", NumenRoot+"apps/desktop/...", NumenRoot+"apps/cli/...")
	if err != nil {
		t.Fatal(err)
	}
	for _, pkg := range ListProductionPackages(pkgs) {
		for _, one := range pkg.Errors {
			t.Errorf("%s does not load: %v", pkg.ID, one)
		}
		switch {
		case IsWithin(pkg.PkgPath, CoreImportPath):
			core = append(core, pkg)
			if IsInLayer(pkg.PkgPath, CoreImportPath, "adapter") || IsInLayer(pkg.PkgPath, CoreImportPath, "internal/adapter") {
				adapters = append(adapters, pkg)
			}
		case IsWithin(pkg.PkgPath, NumenRoot+"apps/desktop"), IsWithin(pkg.PkgPath, NumenRoot+"apps/cli"):
			adapters = append(adapters, pkg)
		}
	}
	return adapters, core
}
