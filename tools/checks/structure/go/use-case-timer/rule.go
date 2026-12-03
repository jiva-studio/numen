// Package usecasetimer is the check `go/use-case-timer`.
package usecasetimer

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

// timeLayerPath selects the layers that hold what the application decides: the use cases and the domain of the core
// and of a plugin. Timers of the technology live below adapter folders and are not selected.
var timeLayerPath = regexp.MustCompile(`/(libs/core/[^/]+|plugins/[^/]+/backend)/(usecase|domain)/`)

// isTimerFunction reports whether name is a function of package time that starts a timer, a ticker or a sleep on the
// machine's time.
func isTimerFunction(name string) bool {
	switch name {
	case "After", "AfterFunc", "NewTimer", "NewTicker", "Tick", "Sleep":
		return true
	}
	return false
}

// timerUse is a use of a function of package time that starts a timer, called or handed on.
type timerUse struct {
	position string
	name     string
}

func isTimeLayerFile(filename string) bool {
	return timeLayerPath.MatchString(filepath.ToSlash(filename)) && !strings.HasSuffix(filename, "_test.go")
}

func getTimerName(object types.Object) string {
	function, ok := object.(*types.Func)
	if !ok || function.Pkg() == nil || function.Pkg().Path() != "time" {
		return ""
	}
	if signature, isSignature := function.Type().(*types.Signature); !isSignature || signature.Recv() != nil {
		return ""
	}
	if isTimerFunction(function.Name()) {
		return "time." + function.Name()
	}
	return ""
}

func getTimerUses(pkgs []*packages.Package) (uses []timerUse, scanned int) {
	visited := map[string]bool{}
	for _, pkg := range pkgs {
		if pkg.TypesInfo == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			position := pkg.Fset.Position(file.Pos())
			if !isTimeLayerFile(position.Filename) || ast.IsGenerated(file) {
				continue
			}
			if !visited[position.Filename] {
				visited[position.Filename] = true
				scanned++
			}
			uses = append(uses, getFileTimerUses(pkg, file, visited)...)
		}
	}
	slices.SortFunc(uses, func(a, b timerUse) int {
		return strings.Compare(a.position+" "+a.name, b.position+" "+b.name)
	})
	return uses, scanned
}

func getFileTimerUses(pkg *packages.Package, file *ast.File, visited map[string]bool) []timerUse {
	var uses []timerUse
	ast.Inspect(file, func(node ast.Node) bool {
		if ident, ok := node.(*ast.Ident); ok {
			uses = appendTimerUse(uses, pkg, ident, visited)
		}
		return true
	})
	return uses
}

func appendTimerUse(uses []timerUse, pkg *packages.Package, ident *ast.Ident, visited map[string]bool) []timerUse {
	name := getTimerName(pkg.TypesInfo.Uses[ident])
	if name == "" {
		return uses
	}
	at := pkg.Fset.Position(ident.Pos())
	key := at.String()
	if visited[key] {
		return uses
	}
	visited[key] = true
	return append(uses, timerUse{position: filepath.ToSlash(at.Filename) + ":" + strconv.Itoa(at.Line), name: name})
}

func checkTimeLayersStartNoTimer(t *testing.T, workspacePkgs [][]*packages.Package, minScanned int) {
	t.Helper()
	scanned := 0
	for _, pkgs := range workspacePkgs {
		uses, count := getTimerUses(pkgs)
		scanned += count
		for _, one := range uses {
			t.Errorf("%s starts a timer with %s in a use case or domain package; take the timer from a port the package declares", one.position, one.name)
		}
	}
	if scanned < minScanned {
		t.Fatalf("%d use case and domain files scanned, want at least %d: the rule is checked against nothing", scanned, minScanned)
	}
}

// Check fails on a use of time.After, time.AfterFunc, time.NewTimer, time.NewTicker, time.Tick or time.Sleep in
// a non-test, non-generated file of a use case or domain package of the core or of a plugin.
func Check(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	var all [][]*packages.Package
	for _, dir := range load.ListWorkspaceModules(t) {
		all = append(all, workspace.ListModule(t, dir))
	}
	checkTimeLayersStartNoTimer(t, all, 200)
}
