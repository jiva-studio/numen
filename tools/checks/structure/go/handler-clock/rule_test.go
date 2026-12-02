package handlerclock

import (
	"go/ast"
	"go/types"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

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
		if function.Pkg() != nil && function.Pkg().Path() == "time" && slices.Contains([]string{"Now", "Since", "Until"}, function.Name()) {
			return "time." + function.Name()
		}
		return ""
	}
	if function.Name() == "Now" && sig.Params().Len() == 0 && sig.Results().Len() == 1 && isTimeTime(sig.Results().At(0).Type()) {
		return "Now"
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
			if !visited[position.Filename] {
				visited[position.Filename] = true
				scanned++
			}
			ast.Inspect(file, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				ident := getCalledIdent(call)
				if ident == nil {
					return true
				}
				name := getClockReadName(pkg.TypesInfo.Uses[ident])
				if name == "" {
					return true
				}
				at := pkg.Fset.Position(ident.Pos())
				key := at.String()
				if visited[key] {
					return true
				}
				visited[key] = true
				reads = append(reads, handlerClockRead{position: filepath.ToSlash(at.Filename) + ":" + strconv.Itoa(at.Line), name: name})
				return true
			})
		}
	}
	slices.SortFunc(reads, func(a, b handlerClockRead) int { return strings.Compare(a.position, b.position) })
	return reads, scanned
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

func writeFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	files["go.mod"] = "module fixture\n\ngo 1.26\n"
	for name, text := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
