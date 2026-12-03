// Package handlerclock is the check `go/handler-clock`.
package handlerclock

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

var handlerPath = regexp.MustCompile(`/plugins/[^/]+/backend/(wire|service)/|/libs/core/[^/]+/adapter/(window|plugin/host[^/]*)/`)

// handlerClockRead is a call of the machine clock or of a clock port method in a handler. A method value handed on is not a call.
type handlerClockRead struct {
	position string
	name     string
}

func isHandlerFile(filename string) bool {
	return handlerPath.MatchString(filepath.ToSlash(filename)) && !strings.HasSuffix(filename, "_test.go")
}

const nowName = "Now"

func isTimeTime(t types.Type) bool {
	named, ok := t.(*types.Named)
	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "time" && named.Obj().Name() == "Time"
}

func getClockReadName(object types.Object) string {
	function, ok := object.(*types.Func)
	if !ok {
		return ""
	}
	sig, ok := function.Type().(*types.Signature)
	if !ok {
		return ""
	}
	if sig.Recv() == nil {
		if function.Pkg() != nil && function.Pkg().Path() == "time" && slices.Contains([]string{nowName, "Since", "Until"}, function.Name()) {
			return "time." + function.Name()
		}
		return ""
	}
	if function.Name() == nowName && sig.Params().Len() == 0 && sig.Results().Len() == 1 && isTimeTime(sig.Results().At(0).Type()) {
		return nowName
	}
	return ""
}

func getCalledIdent(call *ast.CallExpr) *ast.Ident {
	switch fun := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		return fun
	case *ast.SelectorExpr:
		return fun.Sel
	}
	return nil
}

func getHandlerClockReads(pkgs []*packages.Package) (reads []handlerClockRead, scanned int) {
	visited := map[string]bool{}
	for _, pkg := range pkgs {
		if pkg.TypesInfo == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			position := pkg.Fset.Position(file.Pos())
			if !isHandlerFile(position.Filename) || ast.IsGenerated(file) {
				continue
			}
			scanned += countFirstVisit(visited, position.Filename)
			ast.Inspect(file, func(node ast.Node) bool {
				if call, ok := node.(*ast.CallExpr); ok {
					reads = appendClockRead(reads, pkg, call, visited)
				}
				return true
			})
		}
	}
	slices.SortFunc(reads, func(a, b handlerClockRead) int { return strings.Compare(a.position, b.position) })
	return reads, scanned
}

func countFirstVisit(visited map[string]bool, key string) int {
	if visited[key] {
		return 0
	}
	visited[key] = true
	return 1
}

func appendClockRead(reads []handlerClockRead, pkg *packages.Package, call *ast.CallExpr, visited map[string]bool) []handlerClockRead {
	ident := getCalledIdent(call)
	if ident == nil {
		return reads
	}
	name := getClockReadName(pkg.TypesInfo.Uses[ident])
	if name == "" {
		return reads
	}
	at := pkg.Fset.Position(ident.Pos())
	key := at.String()
	if visited[key] {
		return reads
	}
	visited[key] = true
	return append(reads, handlerClockRead{position: filepath.ToSlash(at.Filename) + ":" + strconv.Itoa(at.Line), name: name})
}

func checkHandlersReadNoClock(t *testing.T, workspacePkgs [][]*packages.Package) {
	t.Helper()
	scanned := 0
	for _, pkgs := range workspacePkgs {
		reads, count := getHandlerClockReads(pkgs)
		scanned += count
		for _, one := range reads {
			t.Errorf("%s reads the clock with %s in a handler; the use case reads the time", one.position, one.name)
		}
	}
	if scanned < 20 {
		t.Fatalf("%d handler files scanned: the rule is checked against nothing", scanned)
	}
}

func Check(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	var all [][]*packages.Package
	for _, dir := range load.ListWorkspaceModules(t) {
		all = append(all, workspace.ListModule(t, dir))
	}
	checkHandlersReadNoClock(t, all)
}
