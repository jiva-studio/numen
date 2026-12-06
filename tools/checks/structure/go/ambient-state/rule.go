// Package ambientstate is the check `go/ambient-state`.
package ambientstate

import (
	"go/ast"
	"go/types"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

// ambientLayerPath selects the layers that hold what the application decides: the use cases and the domain of the core
// and of a plugin. The text after the layer folder is the package path.
var ambientLayerPath = regexp.MustCompile(`/(?:libs/core/[^/]+|plugins/[^/]+/backend)/(?:usecase|domain)/(.*)$`)

// ambientPackages are the packages every name of which reads the machine: its randomness and the shape of values at run time.
var ambientPackages = []string{"math/rand", "math/rand/v2", "crypto/rand", "reflect"}

type ambientUse struct {
	position string
	name     string
}

func isAmbientName(object types.Object) string {
	if object == nil || object.Pkg() == nil {
		return ""
	}
	path, name := object.Pkg().Path(), object.Name()
	switch {
	case path == "context" && (name == "Background" || name == "TODO"):
		return "context." + name
	case path == "time" && name == "Local":
		return "time.Local"
	case slices.Contains(ambientPackages, path) && object.Parent() == object.Pkg().Scope():
		return path + "." + name
	}
	return ""
}

// isAmbientLayerFile reports whether the file is a non-test file of a use case or domain package. A package whose
// folder name ends in test, such as connectiontest, builds the parts of a test and is not read.
func isAmbientLayerFile(filename string) bool {
	slashed := filepath.ToSlash(filename)
	found := ambientLayerPath.FindStringSubmatch(slashed)
	if found == nil || strings.HasSuffix(slashed, "_test.go") {
		return false
	}
	folders := strings.Split(filepath.ToSlash(filepath.Dir(found[1])), "/")
	return !slices.ContainsFunc(folders, func(folder string) bool { return strings.HasSuffix(folder, "test") })
}

func getAmbientUses(pkgs []*packages.Package) (uses []ambientUse, scanned int) {
	visited := map[string]bool{}
	for _, pkg := range pkgs {
		if pkg.TypesInfo == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			filename := pkg.Fset.Position(file.Pos()).Filename
			if !isAmbientLayerFile(filename) || ast.IsGenerated(file) {
				continue
			}
			if !visited[filename] {
				visited[filename] = true
				scanned++
			}
			ast.Inspect(file, func(node ast.Node) bool {
				if ident, ok := node.(*ast.Ident); ok {
					uses = appendAmbientUse(uses, pkg, ident, visited)
				}
				return true
			})
		}
	}
	slices.SortFunc(uses, func(a, b ambientUse) int {
		return strings.Compare(a.position+" "+a.name, b.position+" "+b.name)
	})
	return uses, scanned
}

func appendAmbientUse(uses []ambientUse, pkg *packages.Package, ident *ast.Ident, visited map[string]bool) []ambientUse {
	name := isAmbientName(pkg.TypesInfo.Uses[ident])
	if name == "" {
		return uses
	}
	at := pkg.Fset.Position(ident.Pos())
	if key := at.String() + " " + name; !visited[key] {
		visited[key] = true
		return append(uses, ambientUse{position: filepath.ToSlash(at.Filename) + ":" + strconv.Itoa(at.Line), name: name})
	}
	return uses
}

func checkLayersReadNothingAmbient(t *testing.T, workspacePkgs [][]*packages.Package, minScanned int) {
	t.Helper()
	scanned := 0
	for _, pkgs := range workspacePkgs {
		uses, count := getAmbientUses(pkgs)
		scanned += count
		for _, one := range uses {
			t.Errorf("%s reads %s in a use case or domain package; take the value from the caller, a port or the configuration", one.position, one.name)
		}
	}
	if scanned < minScanned {
		t.Fatalf("%d use case and domain files scanned, want at least %d: the rule is checked against nothing", scanned, minScanned)
	}
}

// Check fails on a use of context.Background, context.TODO, time.Local or a name of math/rand, math/rand/v2,
// crypto/rand or reflect in a non-test, non-generated file of a use case or domain package of the core or of a
// plugin, outside a package whose folder name ends in test.
func Check(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	var all [][]*packages.Package
	for _, dir := range load.ListWorkspaceModules(t) {
		all = append(all, workspace.ListModule(t, dir))
	}
	checkLayersReadNothingAmbient(t, all, 200)
}
