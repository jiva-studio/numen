package drivennousecase

import (
	"go/ast"
	"go/types"
	"strings"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

func listViolations(adapters, core []*packages.Package, root string) []load.Finding {
	ports := load.ListPortInterfaces(core, root)
	isUseCaseFunc := func(object types.Object) bool {
		fn, ok := object.(*types.Func)
		if !ok || fn.Pkg() == nil || !load.IsInLayer(fn.Pkg().Path(), root, "usecase") {
			return false
		}
		if recv := fn.Signature().Recv(); recv != nil {
			if named, ok := types.Unalias(load.GetElementType(recv.Type())).(*types.Named); ok && load.IsPortType(named.Obj(), ports) {
				return false
			}
		}
		return true
	}
	isUseCaseType := func(t types.Type) bool {
		if t == nil {
			return false
		}
		if pointer, ok := types.Unalias(t).(*types.Pointer); ok {
			t = pointer.Elem()
		}
		named, ok := types.Unalias(t).(*types.Named)
		return ok && named.Obj().Pkg() != nil && load.IsInLayer(named.Obj().Pkg().Path(), root, "usecase") && !load.IsPortType(named.Obj(), ports)
	}
	driven := map[string]bool{}
	var found []load.Finding
	for _, role := range load.ListAdapterRoles(adapters, core, root) {
		if role.IsDriven() {
			driven[role.PkgPath] = true
			found = append(found, listUseCaseReferences(adapterByPath(adapters, role.PkgPath), root, ports)...)
		}
	}
	seen := map[string]bool{}
	for _, pkg := range append(append([]*packages.Package{}, core...), adapters...) {
		if !seen[pkg.PkgPath] {
			seen[pkg.PkgPath] = true
			found = append(found, listFilledCallbacks(pkg, driven, isUseCaseFunc, isUseCaseType)...)
		}
	}
	return load.SortFindings(found)
}

func listUseCaseReferences(pkg *packages.Package, root string, ports []load.PortInterface) []load.Finding {
	allowed := listInterfaceTypes(pkg)
	isForbidden := func(object types.Object) bool {
		return load.IsInLayer(object.Pkg().Path(), root, "usecase") && !load.IsPortType(object, ports) && !allowed[object]
	}
	return load.ListReferences(pkg, isForbidden, load.GetDeclaredObject)
}

func listInterfaceTypes(pkg *packages.Package) map[types.Object]bool {
	set := map[types.Object]bool{}
	scope := pkg.Types.Scope()
	for _, name := range scope.Names() {
		object := scope.Lookup(name)
		if !object.Exported() {
			continue
		}
		switch object := object.(type) {
		case *types.Func, *types.Var:
			collectNamedTypes(object.Type(), set)
		case *types.TypeName:
			collectDeclaredTypes(object, set)
		}
	}
	return set
}

func collectDeclaredTypes(object *types.TypeName, set map[types.Object]bool) {
	named, ok := object.Type().(*types.Named)
	if !ok {
		return
	}
	for method := range named.Methods() {
		if method.Exported() {
			collectNamedTypes(method.Type(), set)
		}
	}
	switch underlying := named.Underlying().(type) {
	case *types.Struct:
		for field := range underlying.Fields() {
			if field.Exported() {
				collectNamedTypes(field.Type(), set)
			}
		}
	case *types.Interface:
		for method := range underlying.ExplicitMethods() {
			collectNamedTypes(method.Type(), set)
		}
	}
}

func collectNamedTypes(t types.Type, set map[types.Object]bool) {
	switch next := types.Unalias(t).(type) {
	case *types.Named:
		set[next.Obj()] = true
		for arg := range next.TypeArgs().Types() {
			collectNamedTypes(arg, set)
		}
	case *types.Pointer:
		collectNamedTypes(next.Elem(), set)
	case *types.Slice:
		collectNamedTypes(next.Elem(), set)
	case *types.Array:
		collectNamedTypes(next.Elem(), set)
	case *types.Chan:
		collectNamedTypes(next.Elem(), set)
	case *types.Map:
		collectNamedTypes(next.Key(), set)
		collectNamedTypes(next.Elem(), set)
	case *types.Signature:
		for param := range next.Params().Variables() {
			collectNamedTypes(param.Type(), set)
		}
		for result := range next.Results().Variables() {
			collectNamedTypes(result.Type(), set)
		}
	}
}

func listFilledCallbacks(pkg *packages.Package, driven map[string]bool, isUseCaseFunc func(types.Object) bool, isUseCaseType func(types.Type) bool) []load.Finding {
	var found []load.Finding
	add := func(value ast.Expr, name string, isFunc bool) {
		if isUseCaseType(pkg.TypesInfo.TypeOf(value)) || isFunc && callsUseCase(pkg.TypesInfo, value, isUseCaseFunc) {
			found = append(found, load.NewFinding(pkg.Fset, value.Pos(), name))
		}
	}
	for _, file := range pkg.Syntax {
		if strings.HasSuffix(pkg.Fset.Position(file.Pos()).Filename, "_test.go") {
			continue
		}
		ast.Inspect(file, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.CompositeLit:
				for _, element := range node.Elts {
					pair, ok := element.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					key, ok := pair.Key.(*ast.Ident)
					if !ok {
						continue
					}
					if name := getDrivenField(pkg.TypesInfo.Uses[key], driven); name != "" {
						add(pair.Value, name, isFuncField(pkg.TypesInfo.Uses[key]))
					}
				}
			case *ast.AssignStmt:
				for i, left := range node.Lhs {
					selector, ok := left.(*ast.SelectorExpr)
					if !ok || len(node.Lhs) != len(node.Rhs) {
						continue
					}
					if name := getDrivenField(pkg.TypesInfo.Uses[selector.Sel], driven); name != "" {
						add(node.Rhs[i], name, isFuncField(pkg.TypesInfo.Uses[selector.Sel]))
					}
				}
			case *ast.CallExpr:
				fn := getCallee(pkg.TypesInfo, node)
				if fn == nil || fn.Pkg() == nil || !driven[fn.Pkg().Path()] {
					return true
				}
				params := fn.Signature().Params()
				for i, arg := range node.Args {
					if params.Len() == 0 {
						break
					}
					_, isFunc := params.At(min(i, params.Len()-1)).Type().Underlying().(*types.Signature)
					add(arg, fn.Name(), isFunc)
				}
			}
			return true
		})
	}
	return found
}

func getDrivenField(object types.Object, driven map[string]bool) string {
	field, ok := object.(*types.Var)
	if !ok || !field.IsField() || field.Pkg() == nil || !driven[field.Pkg().Path()] {
		return ""
	}
	return field.Pkg().Name() + "." + field.Name()
}

func isFuncField(object types.Object) bool {
	_, ok := object.Type().Underlying().(*types.Signature)
	return ok
}

func getCallee(info *types.Info, call *ast.CallExpr) *types.Func {
	var ident *ast.Ident
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		ident = fun
	case *ast.SelectorExpr:
		ident = fun.Sel
	default:
		return nil
	}
	if fn, ok := info.Uses[ident].(*types.Func); ok {
		return fn
	}
	return nil
}

func callsUseCase(info *types.Info, value ast.Expr, isUseCaseFunc func(types.Object) bool) bool {
	found := false
	ast.Inspect(value, func(node ast.Node) bool {
		if ident, ok := node.(*ast.Ident); ok && isUseCaseFunc(info.Uses[ident]) {
			found = true
		}
		return !found
	})
	return found
}

func adapterByPath(adapters []*packages.Package, path string) *packages.Package {
	for _, pkg := range adapters {
		if pkg.PkgPath == path {
			return pkg
		}
	}
	return nil
}
