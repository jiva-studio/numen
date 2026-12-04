// Package containerclosures is the check `go/container-closures`.
package containerclosures

import (
	"go/ast"
	"go/token"
	"go/types"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

func listCapturedAssignments(pkg *packages.Package) []load.Finding {
	var found []load.Finding
	for _, file := range pkg.Syntax {
		if ast.IsGenerated(file) {
			continue
		}
		ast.Inspect(file, func(node ast.Node) bool {
			literal, ok := node.(*ast.FuncLit)
			if !ok {
				return true
			}
			found = appendLiteralCaptures(found, pkg, literal)
			return true
		})
	}
	return load.SortFindings(found)
}

func appendLiteralCaptures(found []load.Finding, pkg *packages.Package, literal *ast.FuncLit) []load.Finding {
	ast.Inspect(literal.Body, func(inner ast.Node) bool {
		if assign, isAssign := inner.(*ast.AssignStmt); isAssign && assign.Tok == token.DEFINE {
			for _, target := range assign.Lhs {
				if ident, isIdent := target.(*ast.Ident); isIdent && pkg.TypesInfo.Defs[ident] != nil {
					continue
				}
				found = appendCaptured(found, pkg, literal, target)
			}
			return true
		}
		for _, target := range load.GetAssignedTargets(inner) {
			found = appendCaptured(found, pkg, literal, target)
		}
		return true
	})
	return found
}

func appendCaptured(found []load.Finding, pkg *packages.Package, literal *ast.FuncLit, target ast.Expr) []load.Finding {
	root := load.GetRootIdent(target)
	if root == nil {
		return found
	}
	object, ok := pkg.TypesInfo.Uses[root].(*types.Var)
	if !ok || object.IsField() || object.Parent() == pkg.Types.Scope() {
		return found
	}
	if literal.Pos() <= object.Pos() && object.Pos() < literal.End() {
		return found
	}
	return append(found, load.NewFinding(pkg.Fset, target.Pos(), "assigns "+root.Name+", a variable the function literal captures"))
}

func listGenericFunctions(pkg *packages.Package) (found []load.Finding, functions int) {
	for _, file := range pkg.Syntax {
		if ast.IsGenerated(file) {
			continue
		}
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok {
				continue
			}
			functions++
			if function.Type.TypeParams != nil && len(function.Type.TypeParams.List) > 0 {
				found = append(found, load.NewFinding(pkg.Fset, function.Pos(), function.Name.Name+" has a type parameter"))
			}
		}
	}
	return load.SortFindings(found), functions
}

func getContainerPackages(pkgs []*packages.Package) []*packages.Package {
	var found []*packages.Package
	for _, pkg := range pkgs {
		if load.IsWithin(pkg.PkgPath, load.CoreImportPath+"/container") {
			found = append(found, pkg)
		}
	}
	return found
}

func checkTheContainerAssignsNoCapturedVariable(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	pkgs := getContainerPackages(load.GetModulePackages(t, workspace, "libs/core/kernel"))
	if len(pkgs) == 0 {
		t.Fatal("the container package is not loaded: the rule is checked against nothing")
	}
	for _, pkg := range pkgs {
		for _, one := range listCapturedAssignments(pkg) {
			t.Errorf("%s: %s; the container wires values and a closure does not fill them in later", one.Position, one.Name)
		}
	}
}

func checkTheContainerDeclaresNoGenericFunction(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	pkgs := getContainerPackages(load.GetModulePackages(t, workspace, "libs/core/kernel"))
	if len(pkgs) == 0 {
		t.Fatal("the container package is not loaded: the rule is checked against nothing")
	}
	functions := 0
	for _, pkg := range pkgs {
		found, read := listGenericFunctions(pkg)
		for _, one := range found {
			t.Errorf("%s: %s; the container names the types it wires", one.Position, one.Name)
		}
		functions += read
	}
	if functions == 0 {
		t.Fatal("no function of the container read: the rule is checked against nothing")
	}
}

func Check(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	t.Run("AssignsNoCapturedVariable", func(t *testing.T) {
		checkTheContainerAssignsNoCapturedVariable(t, workspace)
	})
	t.Run("DeclaresNoGenericFunction", func(t *testing.T) {
		checkTheContainerDeclaresNoGenericFunction(t, workspace)
	})
}
