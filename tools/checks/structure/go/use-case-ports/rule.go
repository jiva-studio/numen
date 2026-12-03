// Package usecaseports is the check `go/use-case-ports`.
package usecaseports

import (
	"go/ast"
	"go/types"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

func isUseCasePath(path string) bool {
	return strings.Contains(path+"/", "/usecase/") && !load.IsUseCaseTestSupport(path)
}

func isPortPath(path string) bool {
	return strings.Contains(path+"/", "/port/")
}

func isUseCaseMethod(name string) bool {
	return strings.HasPrefix(name, "Execute")
}

func isUseCaseType(named *types.Named) bool {
	for method := range types.NewMethodSet(types.NewPointer(named)).Methods() {
		if isUseCaseMethod(method.Obj().Name()) {
			return true
		}
	}
	return false
}

func listNamedTypes(pkg *packages.Package) []*types.Named {
	var found []*types.Named
	for _, name := range pkg.Types.Scope().Names() {
		object, ok := pkg.Types.Scope().Lookup(name).(*types.TypeName)
		if !ok || object.IsAlias() {
			continue
		}
		if named, isNamed := object.Type().(*types.Named); isNamed && named.TypeParams().Len() == 0 {
			found = append(found, named)
		}
	}
	return found
}

type declaredPort struct {
	named *types.Named
	shape *types.Interface
	pkg   *packages.Package
}

func listPortsAndUseCases(pkgs []*packages.Package) (ports []declaredPort, useCaseTypes []*types.Named) {
	for _, pkg := range pkgs {
		for _, named := range listNamedTypes(pkg) {
			shape, isInterface := named.Underlying().(*types.Interface)
			switch {
			case isInterface && (isUseCasePath(pkg.PkgPath) || isPortPath(pkg.PkgPath)) && shape.NumMethods() > 0:
				ports = append(ports, declaredPort{named, shape, pkg})
			case !isInterface && isUseCasePath(pkg.PkgPath) && isUseCaseType(named):
				useCaseTypes = append(useCaseTypes, named)
			}
		}
	}
	return ports, useCaseTypes
}

func getImplementingUseCase(port declaredPort, useCaseTypes []*types.Named) *types.Named {
	for _, useCase := range useCaseTypes {
		if useCase.Obj().Pkg() != port.pkg.Types && types.Implements(types.NewPointer(useCase), port.shape) {
			return useCase
		}
	}
	return nil
}

func listUseCasesBehindInterfaces(pkgs []*packages.Package) (found []load.Finding, interfaces, useCases int) {
	ports, useCaseTypes := listPortsAndUseCases(pkgs)
	for _, port := range ports {
		useCase := getImplementingUseCase(port, useCaseTypes)
		if useCase == nil {
			continue
		}
		found = append(found, load.NewFinding(port.pkg.Fset, port.named.Obj().Pos(), port.named.Obj().Name()+" is implemented by the use case "+useCase.Obj().Pkg().Name()+"."+useCase.Obj().Name()))
	}
	return load.SortFindings(found), len(ports), len(useCaseTypes)
}

func getUseCaseMethodValue(info *types.Info, expr ast.Expr) *types.Func {
	selector, ok := ast.Unparen(expr).(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	selection, isSelected := info.Selections[selector]
	if !isSelected || selection.Kind() != types.MethodVal {
		return nil
	}
	method, isFunc := selection.Obj().(*types.Func)
	if !isFunc || method.Pkg() == nil || !isUseCasePath(method.Pkg().Path()) || !isUseCaseMethod(method.Name()) {
		return nil
	}
	return method
}

// seamWalk reads one file for method values of use cases handed to another use case package.
type seamWalk struct {
	pkg   *packages.Package
	seen  map[*types.Var]*types.Func
	found []load.Finding
}

func (w *seamWalk) getValue(expr ast.Expr) *types.Func {
	if method := getUseCaseMethodValue(w.pkg.TypesInfo, expr); method != nil {
		return method
	}
	if ident, isIdent := ast.Unparen(expr).(*ast.Ident); isIdent {
		if variable, isVar := w.pkg.TypesInfo.Uses[ident].(*types.Var); isVar {
			return w.seen[variable]
		}
	}
	return nil
}

func (w *seamWalk) report(expr ast.Expr, destination *types.Package, what string) {
	method := w.getValue(expr)
	if method == nil || destination == nil || !isUseCasePath(destination.Path()) || destination == method.Pkg() {
		return
	}
	w.found = append(w.found, load.NewFinding(w.pkg.Fset, expr.Pos(), method.Pkg().Name()+"."+method.Name()+" is passed as a function to "+what+" of the use case package "+destination.Name()))
}

func (w *seamWalk) visit(node ast.Node) bool {
	switch node := node.(type) {
	case *ast.AssignStmt:
		w.visitAssign(node)
	case *ast.CompositeLit:
		w.visitLiteral(node)
	case *ast.CallExpr:
		w.visitCall(node)
	}
	return true
}

func (w *seamWalk) visitAssign(node *ast.AssignStmt) {
	if len(node.Lhs) != len(node.Rhs) {
		return
	}
	for i, target := range node.Lhs {
		w.recordValue(target, node.Rhs[i])
		if selector, isSelector := target.(*ast.SelectorExpr); isSelector {
			if selection, isSelected := w.pkg.TypesInfo.Selections[selector]; isSelected && selection.Kind() == types.FieldVal {
				w.report(node.Rhs[i], selection.Obj().Pkg(), "the field "+selection.Obj().Name())
			}
		}
	}
}

func (w *seamWalk) recordValue(target, value ast.Expr) {
	method := getUseCaseMethodValue(w.pkg.TypesInfo, value)
	if method == nil {
		return
	}
	ident, isIdent := target.(*ast.Ident)
	if !isIdent {
		return
	}
	if variable, isVar := w.pkg.TypesInfo.ObjectOf(ident).(*types.Var); isVar {
		w.seen[variable] = method
	}
}

func (w *seamWalk) visitLiteral(node *ast.CompositeLit) {
	shape, isStruct := types.Unalias(w.pkg.TypesInfo.TypeOf(node)).Underlying().(*types.Struct)
	if !isStruct {
		return
	}
	for i, element := range node.Elts {
		pair, isPair := element.(*ast.KeyValueExpr)
		switch {
		case isPair:
			w.reportKeyedField(pair)
		case i < shape.NumFields():
			w.report(element, shape.Field(i).Pkg(), "the field "+shape.Field(i).Name())
		}
	}
}

func (w *seamWalk) reportKeyedField(pair *ast.KeyValueExpr) {
	key, isIdent := pair.Key.(*ast.Ident)
	if !isIdent {
		return
	}
	if field, isVar := w.pkg.TypesInfo.Uses[key].(*types.Var); isVar {
		w.report(pair.Value, field.Pkg(), "the field "+field.Name())
	}
}

func (w *seamWalk) visitCall(node *ast.CallExpr) {
	var callee types.Object
	switch function := ast.Unparen(node.Fun).(type) {
	case *ast.Ident:
		callee = w.pkg.TypesInfo.Uses[function]
	case *ast.SelectorExpr:
		callee = w.pkg.TypesInfo.Uses[function.Sel]
	}
	if function, isFunc := callee.(*types.Func); isFunc {
		for _, arg := range node.Args {
			w.report(arg, function.Pkg(), "the function "+function.Name())
		}
	}
}

func countUseCaseMethodValues(pkg *packages.Package, file *ast.File) int {
	values := 0
	ast.Inspect(file, func(node ast.Node) bool {
		if expr, isExpr := node.(ast.Expr); isExpr && getUseCaseMethodValue(pkg.TypesInfo, expr) != nil {
			values++
		}
		return true
	})
	return values
}

func listFunctionSeams(pkgs []*packages.Package) (found []load.Finding, values int) {
	for _, pkg := range pkgs {
		for _, file := range pkg.Syntax {
			if ast.IsGenerated(file) {
				continue
			}
			walk := &seamWalk{pkg: pkg, seen: map[*types.Var]*types.Func{}, found: found}
			ast.Inspect(file, walk.visit)
			found = walk.found
			values += countUseCaseMethodValues(pkg, file)
		}
	}
	return load.SortFindings(found), values
}

func listKernelPackages(t *testing.T, workspace load.WorkspacePackages) []*packages.Package {
	t.Helper()
	return load.GetModulePackages(t, workspace, "libs/core/kernel")
}

func getKnownInterfaceExceptions() map[string]string {
	return map[string]string{}
}

func checkNoUseCaseIsBehindAnInterface(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	found, interfaces, useCases := listUseCasesBehindInterfaces(listKernelPackages(t, workspace))
	for _, one := range filterKnownExceptions(t, found) {
		t.Errorf("%s: %s; what use cases share is a rule of the domain or a port an adapter implements", one.Position, one.Name)
	}
	if interfaces == 0 || useCases == 0 {
		t.Fatal("no interface or no use case read: the rule is checked against nothing")
	}
}

func filterKnownExceptions(t *testing.T, found []load.Finding) []load.Finding {
	t.Helper()
	exceptions := getKnownInterfaceExceptions()
	seen := map[string]bool{}
	var rest []load.Finding
	for _, one := range found {
		if _, isKnown := exceptions[one.Name]; isKnown {
			seen[one.Name] = true
			continue
		}
		rest = append(rest, one)
	}
	for name := range exceptions {
		if !seen[name] {
			t.Errorf("the exception %q is no longer a finding: remove it from getKnownInterfaceExceptions", name)
		}
	}
	return rest
}

func checkNoUseCaseIsPassedAsAFunction(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	found, values := listFunctionSeams(listKernelPackages(t, workspace))
	for _, one := range found {
		t.Errorf("%s: %s; what use cases share is a rule of the domain or a port an adapter implements", one.Position, one.Name)
	}
	if values == 0 {
		t.Fatal("no method value of a use case read: the rule is checked against nothing")
	}
}

func Check(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	t.Run("NoUseCaseImplementsAnInterfaceOfAnotherPackage", func(t *testing.T) {
		checkNoUseCaseIsBehindAnInterface(t, workspace)
	})
	t.Run("NoUseCaseIsPassedAsAFunction", func(t *testing.T) {
		checkNoUseCaseIsPassedAsAFunction(t, workspace)
	})
}
