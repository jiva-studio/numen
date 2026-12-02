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

	"golang.org/x/tools/go/packages"
)

var timerPath = regexp.MustCompile(`/plugins/[^/]+/backend/(usecase|domain)/|/libs/core/[^/]+/(usecase|domain)/`)

var timerFunctions = []string{"After", "AfterFunc", "NewTimer", "NewTicker", "Tick"}

type timerUse struct {
	position string
	name     string
}

func isTimerFile(filename string) bool {
	return timerPath.MatchString(filepath.ToSlash(filename)) && !strings.HasSuffix(filename, "_test.go")
}

func getTimerName(object types.Object) string {
	function, ok := object.(*types.Func)
	if !ok || function.Pkg() == nil || function.Pkg().Path() != "time" {
		return ""
	}
	if sig, ok := function.Type().(*types.Signature); !ok || sig.Recv() != nil {
		return ""
	}
	if slices.Contains(timerFunctions, function.Name()) {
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
			if !isTimerFile(position.Filename) || ast.IsGenerated(file) {
				continue
			}
			if !visited[position.Filename] {
				visited[position.Filename] = true
				scanned++
			}
			ast.Inspect(file, func(node ast.Node) bool {
				ident, ok := node.(*ast.Ident)
				if !ok {
					return true
				}
				name := getTimerName(pkg.TypesInfo.Uses[ident])
				if name == "" {
					return true
				}
				at := pkg.Fset.Position(ident.Pos())
				key := at.String()
				if visited[key] {
					return true
				}
				visited[key] = true
				uses = append(uses, timerUse{position: filepath.ToSlash(at.Filename) + ":" + strconv.Itoa(at.Line), name: name})
				return true
			})
		}
	}
	slices.SortFunc(uses, func(a, b timerUse) int { return strings.Compare(a.position, b.position) })
	return uses, scanned
}

func checkUseCasesStartNoTimer(t *testing.T, workspacePkgs [][]*packages.Package) {
	t.Helper()
	scanned := 0
	for _, pkgs := range workspacePkgs {
		uses, count := getTimerUses(pkgs)
		scanned += count
		for _, one := range uses {
			t.Errorf("%s uses %s in a use case or domain; the clock port provides After and Wait", one.position, one.name)
		}
	}
	if scanned < 20 {
		t.Fatalf("%d use case files scanned: the rule is checked against nothing", scanned)
	}
}
