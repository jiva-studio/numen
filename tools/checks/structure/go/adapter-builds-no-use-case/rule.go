// Package adapterbuildsnousecase is the check `go/adapter-builds-no-use-case`.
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

func newCoreScope(root string) scope {
	quoted := regexp.QuoteMeta(root)
	return scope{
		adapters: regexp.MustCompile(`^` + quoted + `/(adapter|internal/adapter|internal/adapterlib)(/|$)`),
		useCases: regexp.MustCompile(`^` + quoted + `/usecase(/|$)`),
	}
}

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
				if call, ok := node.(*ast.CallExpr); ok {
					found = append(found, getCallConstructions(pkg, call, layout)...)
				}
				return true
			})
		}
	}
	return load.SortFindings(found), read
}

func getCallConstructions(pkg *packages.Package, call *ast.CallExpr, layout scope) []load.Finding {
	name := getCalleeName(call.Fun)
	if name == nil || !isConstructorName(name.Name) {
		return nil
	}
	switch pkg.TypesInfo.Uses[name].(type) {
	case *types.Func, *types.Var:
	default:
		return nil
	}
	var found []load.Finding
	for _, result := range listResultTypes(pkg.TypesInfo.TypeOf(call)) {
		if built := getUseCaseType(result, layout.useCases); built != nil {
			found = append(found, load.NewFinding(pkg.Fset, call.Pos(), name.Name+" builds "+built.Obj().Pkg().Name()+"."+built.Obj().Name()))
		}
	}
	return found
}

func Check(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	core := load.GetModulePackages(t, workspace, "libs/core/kernel")
	reportConstructions(t, "the core", core, newCoreScope(load.CoreImportPath))
	var plugins []*packages.Package
	for _, dir := range load.ListPluginModules(t) {
		plugins = append(plugins, load.GetModulePackages(t, workspace, filepath.Join("plugins", filepath.Base(dir)))...)
	}
	reportConstructions(t, "the plugins", plugins, newPluginScope(load.PluginsPrefix))
}

func reportConstructions(t *testing.T, name string, pkgs []*packages.Package, layout scope) {
	t.Helper()
	found, read := getUseCaseConstructions(pkgs, layout)
	for _, one := range found {
		t.Errorf("%s: %s; an adapter takes the use case it needs and the composition root builds it", one.Position, one.Name)
	}
	if read == 0 {
		t.Errorf("no adapter package of %s was read: the rule is checked against nothing", name)
	}
}
