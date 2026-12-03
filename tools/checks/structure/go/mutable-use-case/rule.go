// Package mutableusecase is the check `go/mutable-use-case`.
package mutableusecase

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

func isUseCaseOrAdapterPath(path string) bool {
	if load.IsUseCaseTestSupport(path) {
		return false
	}
	return strings.Contains(path+"/", "/usecase/") || strings.Contains(path+"/", "/adapter/")
}

func isUseCaseMethodSet(named *types.Named) bool {
	for method := range types.NewMethodSet(types.NewPointer(named)).Methods() {
		if strings.HasPrefix(method.Obj().Name(), "Execute") {
			return true
		}
	}
	return false
}

func getReceiverIdent(function *ast.FuncDecl) *ast.Ident {
	if function.Recv == nil || len(function.Recv.List) == 0 || len(function.Recv.List[0].Names) == 0 {
		return nil
	}
	return function.Recv.List[0].Names[0]
}

func isAssigningThroughReceiver(function *ast.FuncDecl, info *types.Info, receiver *ast.Ident) bool {
	if receiver == nil {
		return false
	}
	isAssigned := false
	ast.Inspect(function.Body, func(node ast.Node) bool {
		for _, target := range load.GetAssignedTargets(node) {
			if _, isSelector := target.(*ast.SelectorExpr); !isSelector {
				continue
			}
			if root := load.GetRootIdent(target); root != nil && info.Uses[root] == info.Defs[receiver] {
				isAssigned = true
			}
		}
		return !isAssigned
	})
	return isAssigned
}

func listFunctions(pkg *packages.Package) []*ast.FuncDecl {
	var functions []*ast.FuncDecl
	for _, file := range pkg.Syntax {
		if ast.IsGenerated(file) {
			continue
		}
		for _, declaration := range file.Decls {
			if function, ok := declaration.(*ast.FuncDecl); ok {
				functions = append(functions, function)
			}
		}
	}
	return functions
}

func getUseCaseReceiver(pkg *packages.Package, function *ast.FuncDecl) (named *types.Named, isPointer, ok bool) {
	object, ok := pkg.TypesInfo.Defs[function.Name].(*types.Func)
	if !ok {
		return nil, false, false
	}
	signature, ok := object.Type().(*types.Signature)
	if !ok {
		return nil, false, false
	}
	receiverType := signature.Recv().Type()
	pointer, isPointer := receiverType.(*types.Pointer)
	if isPointer {
		receiverType = pointer.Elem()
	}
	named, ok = receiverType.(*types.Named)
	if !ok || !isUseCaseMethodSet(named) {
		return nil, false, false
	}
	return named, isPointer, true
}

func listPackageMutatingWithMethods(pkg *packages.Package) (found []load.Finding, useCases int) {
	for _, function := range listFunctions(pkg) {
		if function.Recv == nil || function.Body == nil {
			continue
		}
		named, isPointer, ok := getUseCaseReceiver(pkg, function)
		if !ok {
			continue
		}
		if function.Name.Name == "Execute" {
			useCases++
		}
		if strings.HasPrefix(function.Name.Name, "With") && isPointer && isAssigningThroughReceiver(function, pkg.TypesInfo, getReceiverIdent(function)) {
			found = append(found, load.NewFinding(pkg.Fset, function.Pos(), named.Obj().Name()+"."+function.Name.Name+" changes the use case after construction"))
		}
	}
	return found, useCases
}

func listMutatingWithMethods(pkgs []*packages.Package) (found []load.Finding, useCases int) {
	for _, pkg := range pkgs {
		if !strings.Contains(pkg.PkgPath+"/", "/usecase/") || load.IsUseCaseTestSupport(pkg.PkgPath) {
			continue
		}
		one, count := listPackageMutatingWithMethods(pkg)
		found = append(found, one...)
		useCases += count
	}
	return load.SortFindings(found), useCases
}

func isConstructorName(name string) bool {
	return strings.HasPrefix(name, "New") || strings.HasPrefix(name, "new")
}

func isFunctionField(field *types.Var) bool {
	_, isSignature := field.Type().Underlying().(*types.Signature)
	return field.IsField() && field.Exported() && isSignature
}

func countFunctionFields(pkg *packages.Package) int {
	fields := 0
	for _, name := range pkg.Types.Scope().Names() {
		object, ok := pkg.Types.Scope().Lookup(name).(*types.TypeName)
		if !ok || object.IsAlias() {
			continue
		}
		shape, isStruct := object.Type().Underlying().(*types.Struct)
		if !isStruct {
			continue
		}
		for field := range shape.Fields() {
			if isFunctionField(field) {
				fields++
			}
		}
	}
	return fields
}

func getAssignedField(info *types.Info, target ast.Expr) *types.Var {
	selector, isSelector := target.(*ast.SelectorExpr)
	if !isSelector {
		return nil
	}
	selection, isSelected := info.Selections[selector]
	if !isSelected || selection.Kind() != types.FieldVal {
		return nil
	}
	field, isVar := selection.Obj().(*types.Var)
	if !isVar {
		return nil
	}
	return field
}

func listLateAssignments(pkg *packages.Package, node ast.Node) []load.Finding {
	assign, isAssign := node.(*ast.AssignStmt)
	if !isAssign || assign.Tok != token.ASSIGN {
		return nil
	}
	var found []load.Finding
	for _, target := range assign.Lhs {
		field := getAssignedField(pkg.TypesInfo, target)
		if field != nil && isFunctionField(field) && field.Pkg() != nil && isUseCaseOrAdapterPath(field.Pkg().Path()) {
			found = append(found, load.NewFinding(pkg.Fset, target.Pos(), "assigns the function field "+field.Name()+" after construction"))
		}
	}
	return found
}

func listLateFunctionFields(pkgs []*packages.Package) (found []load.Finding, fields int) {
	for _, pkg := range pkgs {
		if isUseCaseOrAdapterPath(pkg.PkgPath) {
			fields += countFunctionFields(pkg)
		}
		for _, function := range listFunctions(pkg) {
			if function.Body == nil || function.Recv == nil && isConstructorName(function.Name.Name) {
				continue
			}
			ast.Inspect(function.Body, func(node ast.Node) bool {
				found = append(found, listLateAssignments(pkg, node)...)
				return true
			})
		}
	}
	return load.SortFindings(found), fields
}

func listWorkspaceProductionPackages(t *testing.T, workspace load.WorkspacePackages) []*packages.Package {
	t.Helper()
	var all []*packages.Package
	for _, dir := range load.ListWorkspaceModules(t) {
		all = append(all, load.ListProductionPackages(workspace.ListModule(t, dir))...)
	}
	return all
}

func checkNoUseCaseHasAMutatingWithMethod(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	found, useCases := listMutatingWithMethods(listWorkspaceProductionPackages(t, workspace))
	for _, one := range found {
		t.Errorf("%s: %s; a use case is complete when its constructor returns", one.Position, one.Name)
	}
	if useCases == 0 {
		t.Fatal("no use case read: the rule is checked against nothing")
	}
}

func checkNoFunctionFieldIsAssignedAfterConstruction(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	found, fields := listLateFunctionFields(listWorkspaceProductionPackages(t, workspace))
	for _, one := range found {
		t.Errorf("%s: %s; a struct is complete when its constructor returns", one.Position, one.Name)
	}
	if fields == 0 {
		t.Fatal("no exported function field of a use case or adapter read: the rule is checked against nothing")
	}
}

func Check(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	t.Run("ConstructorsReportCounts", func(t *testing.T) {
		reportConstructorCounts(t, workspace)
	})
	t.Run("NoUseCaseHasAMutatingWithMethod", func(t *testing.T) {
		checkNoUseCaseHasAMutatingWithMethod(t, workspace)
	})
	t.Run("NoFunctionFieldIsAssignedAfterConstruction", func(t *testing.T) {
		checkNoFunctionFieldIsAssignedAfterConstruction(t, workspace)
	})
}

func isReturningError(pkg *packages.Package, function *ast.FuncDecl) bool {
	results := function.Type.Results
	return results != nil && len(results.List) > 1 && types.Identical(pkg.TypesInfo.TypeOf(results.List[len(results.List)-1].Type), types.Universe.Lookup("error").Type())
}

func countConstructors(pkg *packages.Package) (withError, withoutError int) {
	for _, file := range pkg.Syntax {
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || function.Recv != nil || !strings.HasPrefix(function.Name.Name, "New") {
				continue
			}
			if isReturningError(pkg, function) {
				withError++
			} else {
				withoutError++
			}
		}
	}
	return withError, withoutError
}

func reportConstructorCounts(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	kernelDir, err := filepath.Abs(filepath.Join(load.RepoRootDir, "libs/core/kernel"))
	if err != nil {
		t.Fatal(err)
	}
	withError, withoutError := 0, 0
	for _, pkg := range load.ListProductionPackages(workspace.ListModule(t, kernelDir)) {
		if !isUseCaseOrAdapterPath(pkg.PkgPath) {
			continue
		}
		with, without := countConstructors(pkg)
		withError += with
		withoutError += without
	}
	t.Logf("constructors of use cases and adapters that return an error: %d, that do not: %d", withError, withoutError)
}
