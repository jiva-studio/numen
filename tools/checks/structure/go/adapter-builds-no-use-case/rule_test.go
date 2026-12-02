package adapterbuildsnousecase

import (
	"go/ast"
	"go/types"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

// scope names the packages of one module that hold adapters and the packages that hold its use cases.
type scope struct {
	adapters *regexp.Regexp
	useCases *regexp.Regexp
}

// newCoreScope is the scope of a core module: `adapter`, `internal/adapter` and `internal/adapterlib` hold adapters.
func newCoreScope(root string) scope {
	quoted := regexp.QuoteMeta(root)
	return scope{
		adapters: regexp.MustCompile(`^` + quoted + `/(adapter|internal/adapter|internal/adapterlib)(/|$)`),
		useCases: regexp.MustCompile(`^` + quoted + `/usecase(/|$)`),
	}
}

// newPluginScope is the scope of the plugins below prefix: `wire` and `internal/adapter` of a backend hold adapters;
// `service` is the composition root of a plugin backend and builds use cases.
func newPluginScope(prefix string) scope {
	quoted := regexp.QuoteMeta(prefix)
	return scope{
		adapters: regexp.MustCompile(`^` + quoted + `[^/]+/backend/(wire|internal/adapter)(/|$)`),
		useCases: regexp.MustCompile(`^` + quoted + `[^/]+/backend/usecase(/|$)`),
	}
}

func getCalleeName(fun ast.Expr) *ast.Ident {
	for {
		switch expr := fun.(type) {
		case *ast.ParenExpr:
			fun = expr.X
		case *ast.IndexExpr:
			fun = expr.X
		case *ast.IndexListExpr:
			fun = expr.X
		case *ast.Ident:
			return expr
		case *ast.SelectorExpr:
			return expr.Sel
		default:
			return nil
		}
	}
}

func isConstructorName(name string) bool {
	return strings.HasPrefix(name, "New") || strings.HasPrefix(name, "With")
}

func listResultTypes(t types.Type) []types.Type {
	if tuple, ok := t.(*types.Tuple); ok {
		results := make([]types.Type, tuple.Len())
		for i := range results {
			results[i] = tuple.At(i).Type()
		}
		return results
	}
	return []types.Type{t}
}

// getUseCaseType returns the named type, declared in a use case package, that a result is or points to.
func getUseCaseType(result types.Type, useCases *regexp.Regexp) *types.Named {
	if pointer, ok := types.Unalias(result).(*types.Pointer); ok {
		result = pointer.Elem()
	}
	named, ok := types.Unalias(result).(*types.Named)
	if !ok || named.Obj().Pkg() == nil || !useCases.MatchString(named.Obj().Pkg().Path()) {
		return nil
	}
	return named
}

// getUseCaseConstructions lists the calls, in the non-test code of the adapter packages of the layout, of a function,
// method or function-valued field named `New...` or `With...` whose result is a type declared in a use case package.
// The decision is by the type of the result.
func getUseCaseConstructions(pkgs []*packages.Package, layout scope) ([]load.Finding, int) {
	var found []load.Finding
	read := 0
	for _, pkg := range pkgs {
		if !layout.adapters.MatchString(pkg.PkgPath) || pkg.TypesInfo == nil {
			continue
		}
		read++
		for _, file := range pkg.Syntax {
			if strings.HasSuffix(filepath.Base(pkg.Fset.File(file.Pos()).Name()), "_test.go") {
				continue
			}
			ast.Inspect(file, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				name := getCalleeName(call.Fun)
				if name == nil || !isConstructorName(name.Name) {
					return true
				}
				switch pkg.TypesInfo.Uses[name].(type) {
				case *types.Func, *types.Var:
				default:
					return true
				}
				for _, result := range listResultTypes(pkg.TypesInfo.TypeOf(call)) {
					if built := getUseCaseType(result, layout.useCases); built != nil {
						found = append(found, load.NewFinding(pkg.Fset, call.Pos(), name.Name+" builds "+built.Obj().Pkg().Name()+"."+built.Obj().Name()))
					}
				}
				return true
			})
		}
	}
	return load.SortFindings(found), read
}

func checkNoAdapterBuildsAUseCase(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	core := load.GetModulePackages(t, workspace, "libs/core/kernel")
	found, read := getUseCaseConstructions(core, newCoreScope(load.CoreImportPath))
	for _, one := range found {
		t.Errorf("%s: %s; an adapter takes the use case it needs and the composition root builds it", one.Position, one.Name)
	}
	if read == 0 {
		t.Fatal("no adapter package of the core was read: the rule is checked against nothing")
	}
	var plugins []*packages.Package
	for _, dir := range load.ListPluginModules(t) {
		plugins = append(plugins, load.GetModulePackages(t, workspace, "plugins/"+filepath.Base(dir))...)
	}
	found, read = getUseCaseConstructions(plugins, newPluginScope(load.PluginsPrefix))
	for _, one := range found {
		t.Errorf("%s: %s; a plugin adapter and wire take the use case they need and service builds it", one.Position, one.Name)
	}
	if read == 0 {
		t.Fatal("no adapter or wire package of a plugin was read: the rule is checked against nothing")
	}
}
