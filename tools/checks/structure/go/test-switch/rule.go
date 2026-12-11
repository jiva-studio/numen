// Package testswitch is the check `go/test-switch`.
package testswitch

import (
	"go/ast"
	"go/token"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

// shippedPath selects the modules a release build holds: the apps, the libs and the plugins.
var shippedPath = regexp.MustCompile(`^(?:apps|libs|plugins)/[^/]+/`)

const testEnvPrefix = "NUMEN_TEST_"

type switchUse struct {
	position string
	what     string
}

func isMockName(name string) bool {
	return strings.HasPrefix(name, "Mock") || strings.HasPrefix(name, "IsMock") ||
		strings.HasPrefix(name, "mock") || strings.HasPrefix(name, "isMock")
}

func getSwitchName(pkg *packages.Package, node ast.Node) string {
	switch node := node.(type) {
	case *ast.Ident:
		if pkg.TypesInfo.Defs[node] != nil && isMockName(node.Name) {
			return "the name " + node.Name
		}
	case *ast.BasicLit:
		if text, err := strconv.Unquote(node.Value); node.Kind == token.STRING && err == nil && strings.Contains(text, testEnvPrefix) {
			return "the text " + testEnvPrefix
		}
	}
	return ""
}

func getFileSwitchUses(pkg *packages.Package, file *ast.File) []switchUse {
	var uses []switchUse
	ast.Inspect(file, func(node ast.Node) bool {
		if what := getSwitchName(pkg, node); what != "" {
			at := pkg.Fset.Position(node.Pos())
			uses = append(uses, switchUse{position: filepath.ToSlash(at.Filename) + ":" + strconv.Itoa(at.Line), what: what})
		}
		return true
	})
	return uses
}

func getSwitchUses(root string, pkgs []*packages.Package) (uses []switchUse, scanned int) {
	visited := map[string]bool{}
	for _, pkg := range pkgs {
		if pkg.TypesInfo == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			filename := pkg.Fset.Position(file.Pos()).Filename
			if isUnshippedFile(root, filename) || ast.IsGenerated(file) {
				continue
			}
			if !visited[filename] {
				visited[filename] = true
				scanned++
			}
			uses = append(uses, getFileSwitchUses(pkg, file)...)
		}
	}
	slices.SortFunc(uses, func(a, b switchUse) int { return strings.Compare(a.position+" "+a.what, b.position+" "+b.what) })
	return slices.CompactFunc(uses, func(a, b switchUse) bool { return a == b }), scanned
}

func checkShippedCodeHasNoTestSwitch(t *testing.T, root string, workspacePkgs [][]*packages.Package, minScanned int) {
	t.Helper()
	scanned := 0
	for _, pkgs := range workspacePkgs {
		uses, count := getSwitchUses(root, pkgs)
		scanned += count
		for _, one := range uses {
			t.Errorf("%s holds %s in code that is built without the numen_debug tag; move it into a file with that tag or into a test", one.position, one.what)
		}
	}
	if scanned < minScanned {
		t.Fatalf("%d files scanned, want at least %d: the rule is checked against nothing", scanned, minScanned)
	}
}

// Check fails, in the apps, libs and plugins and not in tools, on a string literal that holds NUMEN_TEST_ and on a
// declared name that starts with Mock, IsMock, mock or isMock in a non-test, non-generated Go file that is built
// without the numen_debug tag, outside a testsupport folder and a folder whose name ends in test.
func Check(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	var all [][]*packages.Package
	for _, dir := range load.ListWorkspaceModules(t) {
		all = append(all, workspace.ListModule(t, dir))
	}
	checkShippedCodeHasNoTestSwitch(t, load.RepoRootDir, all, 1000)
}

func getRelativePath(root, filename string) string {
	if absolute, err := filepath.Abs(root); err == nil {
		root = absolute
	}
	for _, path := range []*string{&root, &filename} {
		if resolved, err := filepath.EvalSymlinks(*path); err == nil {
			*path = resolved
		}
	}
	rel, err := filepath.Rel(root, filename)
	if err != nil {
		return ""
	}
	return filepath.ToSlash(rel)
}

func isUnshippedFile(root, filename string) bool {
	rel := getRelativePath(root, filename)
	if !shippedPath.MatchString(rel) || strings.HasSuffix(rel, "_test.go") {
		return true
	}
	return slices.ContainsFunc(strings.Split(path.Dir(rel), "/"), func(folder string) bool {
		return folder == "testsupport" || strings.HasSuffix(folder, "test")
	})
}
