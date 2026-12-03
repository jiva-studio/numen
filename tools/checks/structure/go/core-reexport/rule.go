// Package corereexport is the check `go/core-reexport`.
package corereexport

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

func getReexports(pkgs []*packages.Package, isRepo func(path string) bool) ([]load.Finding, int) {
	var found []load.Finding
	read := 0
	for _, pkg := range pkgs {
		scope := pkg.Types.Scope()
		for _, name := range scope.Names() {
			object, ok := scope.Lookup(name).(*types.TypeName)
			if !ok {
				continue
			}
			read++
			if one, isReexport := getAliasFinding(pkg, object, isRepo); isReexport {
				found = append(found, one)
			}
		}
		found = append(found, getForwarders(pkg, isRepo)...)
	}
	return load.SortFindings(found), read
}

func getAliasFinding(pkg *packages.Package, object *types.TypeName, isRepo func(path string) bool) (load.Finding, bool) {
	if !object.IsAlias() {
		return load.Finding{}, false
	}
	switch target := types.Unalias(object.Type()).(type) {
	case *types.Named:
		if target.Obj().Pkg() == nil {
			return load.Finding{}, false
		}
		path := target.Obj().Pkg().Path()
		if path != pkg.PkgPath && isRepo(path) {
			return load.NewFinding(pkg.Fset, object.Pos(),
				pkg.Types.Name()+"."+object.Name()+" = "+path+"."+target.Obj().Name()), true
		}
	case *types.Interface:
		return load.NewFinding(pkg.Fset, object.Pos(),
			pkg.Types.Name()+"."+object.Name()+" is an alias of an unnamed interface"), true
	}
	return load.Finding{}, false
}

func getForwardedPackage(pkg *packages.Package, expr ast.Expr, isRepo func(string) bool) (string, bool) {
	selector, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	ident, ok := selector.X.(*ast.Ident)
	if !ok {
		return "", false
	}
	imported, ok := pkg.TypesInfo.Uses[ident].(*types.PkgName)
	if !ok || imported.Imported().Path() == pkg.PkgPath || !isRepo(imported.Imported().Path()) {
		return "", false
	}
	return imported.Imported().Path() + "." + selector.Sel.Name, true
}

func getForwarders(pkg *packages.Package, isRepo func(string) bool) []load.Finding {
	var found []load.Finding
	for _, file := range pkg.Syntax {
		for _, decl := range file.Decls {
			switch decl := decl.(type) {
			case *ast.GenDecl:
				found = append(found, getValueForwarders(pkg, decl, isRepo)...)
			case *ast.FuncDecl:
				if target, ok := getForwardedCall(pkg, decl, isRepo); ok {
					found = append(found, load.NewFinding(pkg.Fset, decl.Name.Pos(),
						pkg.Types.Name()+"."+decl.Name.Name+" forwards to "+target))
				}
			}
		}
	}
	return found
}

func getValueForwarders(pkg *packages.Package, decl *ast.GenDecl, isRepo func(string) bool) []load.Finding {
	if decl.Tok != token.VAR && decl.Tok != token.CONST {
		return nil
	}
	var found []load.Finding
	for _, spec := range decl.Specs {
		value, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		for i, expr := range value.Values {
			if target, ok := getForwardedPackage(pkg, expr, isRepo); ok && i < len(value.Names) && value.Names[i].IsExported() {
				found = append(found, load.NewFinding(pkg.Fset, value.Names[i].Pos(),
					pkg.Types.Name()+"."+value.Names[i].Name+" = "+target))
			}
		}
	}
	return found
}

func getForwardedCall(pkg *packages.Package, decl *ast.FuncDecl, isRepo func(string) bool) (string, bool) {
	if decl.Body == nil || len(decl.Body.List) != 1 || decl.Recv != nil || !decl.Name.IsExported() {
		return "", false
	}
	invoked, ok := getOnlyExpr(decl.Body.List[0]).(*ast.CallExpr)
	if !ok {
		return "", false
	}
	target, ok := getForwardedPackage(pkg, invoked.Fun, isRepo)
	if !ok {
		return "", false
	}
	selector, ok := invoked.Fun.(*ast.SelectorExpr)
	callee, isFunc := pkg.TypesInfo.Uses[selector.Sel].(*types.Func)
	own, isOwn := pkg.TypesInfo.Defs[decl.Name].(*types.Func)
	if !ok || !isFunc || !isOwn || !types.Identical(own.Type(), callee.Type()) {
		return "", false
	}
	if !isPassingParams(decl, invoked) {
		return "", false
	}
	return target, true
}

func getOnlyExpr(stmt ast.Stmt) ast.Expr {
	switch stmt := stmt.(type) {
	case *ast.ReturnStmt:
		if len(stmt.Results) != 1 {
			return nil
		}
		return stmt.Results[0]
	case *ast.ExprStmt:
		return stmt.X
	}
	return nil
}

func isPassingParams(decl *ast.FuncDecl, invoked *ast.CallExpr) bool {
	var params []string
	for _, field := range decl.Type.Params.List {
		for _, name := range field.Names {
			params = append(params, name.Name)
		}
	}
	var args []string
	for _, arg := range invoked.Args {
		ident, ok := arg.(*ast.Ident)
		if !ok {
			return false
		}
		args = append(args, ident.Name)
	}
	return slices.Equal(params, args)
}

func isRepoPath(path string) bool {
	return strings.HasPrefix(path, load.NumenRoot)
}

func Check(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	pkgs := load.GetModulePackages(t, workspace, "libs/core/kernel")
	found, read := getReexports(pkgs, isRepoPath)
	for _, one := range found {
		t.Errorf("%s re-exports %s: name the type in the package that declares it", one.Position, one.Name)
	}

	// The planted fixture of the rule is found by getReexports; a walk that read no package or no type name checks nothing.
	if len(pkgs) == 0 || read == 0 {
		t.Fatalf("%d packages of libs/core/kernel and %d type names read: the rule is checked against nothing", len(pkgs), read)
	}
}
