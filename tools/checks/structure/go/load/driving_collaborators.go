package load

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

// ListSequencedCollaborators returns each method of a type in the scope that gives a collaborator a value it took
// from the answer of another collaborator the type holds: the second call depends on the first. A collaborator is
// a field whose type is declared in another package, and a call without arguments reads state and answers
// nothing a later call can depend on. Two calls that do not feed each other are not a sequence. The count is the
// methods read.
func ListSequencedCollaborators(pkgs []*packages.Package, scope BranchScope) (found []Finding, functions int) {
	for _, pkg := range pkgs {
		if !scope.HasPackage(pkg.PkgPath) {
			continue
		}
		for _, function := range listBodies(pkg) {
			if function.Recv == nil {
				continue
			}
			functions++
			if finding, ok := newBranchReader(pkg, scope, function).getSequenceFinding(); ok {
				found = append(found, finding)
			}
		}
	}
	return SortFindings(found), functions
}

func (r *branchReader) getCollaborator(call *ast.CallExpr) (types.Object, bool) {
	selector, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return nil, false
	}
	selection := r.pkg.TypesInfo.Selections[selector]
	if selection == nil {
		return nil, false
	}
	if selection.Kind() == types.MethodVal {
		if r.isReceiver(selector.X) || !r.isRepositoryBehavior(selection.Recv()) {
			return nil, false
		}
		return r.getHeldField(selector.X), true
	}
	if selection.Kind() == types.FieldVal {
		signature, ok := types.Unalias(selection.Obj().Type()).(*types.Signature)
		if ok && isContextFirst(signature) {
			return selection.Obj(), true
		}
	}
	return nil, false
}

func isContextFirst(signature *types.Signature) bool {
	return signature.Params().Len() > 0 && types.TypeString(signature.Params().At(0).Type(), nil) == "context.Context"
}

func (r *branchReader) isReceiver(expr ast.Expr) bool {
	id, ok := ast.Unparen(expr).(*ast.Ident)
	return ok && r.receiver != nil && r.pkg.TypesInfo.Uses[id] == r.receiver
}

func (r *branchReader) isRepositoryBehavior(t types.Type) bool {
	named := getNamedType(t)
	if named == nil || named.Obj().Pkg() == nil || !IsWithin(named.Obj().Pkg().Path(), r.scope.repo) {
		return false
	}
	return !isDomainData(named) && !isMessage(named)
}

func isMessage(t *types.Named) bool {
	for method := range types.NewMethodSet(types.NewPointer(t)).Methods() {
		if method.Obj().Name() == "ProtoReflect" {
			return true
		}
	}
	return false
}

func (r *branchReader) getHeldField(expr ast.Expr) types.Object {
	for {
		switch one := ast.Unparen(expr).(type) {
		case *ast.IndexExpr:
			expr = one.X
		case *ast.SelectorExpr:
			if r.isReceiver(one.X) {
				return r.getFieldOf(one)
			}
			expr = one.X
		default:
			return nil
		}
	}
}

func (r *branchReader) getFieldOf(selector *ast.SelectorExpr) types.Object {
	selection := r.pkg.TypesInfo.Selections[selector]
	if selection == nil || selection.Kind() != types.FieldVal {
		return nil
	}
	return selection.Obj()
}

func (r *branchReader) getSequenceFinding() (Finding, bool) {
	r.readOrigins()
	var fields []string
	ast.Inspect(r.function.Body, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok {
			fields = append(fields, r.listSequencedFields(call)...)
		}
		return true
	})
	if len(fields) == 0 {
		return Finding{}, false
	}
	slices.Sort(fields)
	fields = slices.Compact(fields)
	return NewFinding(r.pkg.Fset, r.function.Pos(), r.function.Name.Name+" sequences "+strings.Join(fields, ", ")), true
}

func (r *branchReader) listSequencedFields(call *ast.CallExpr) []string {
	to, ok := r.getHeldCollaborator(call)
	if !ok {
		return nil
	}
	selector, isSelector := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !isSelector {
		return nil
	}
	var fields []string
	for _, from := range r.getOrigins(append(slices.Clone(call.Args), selector.X)...) {
		if from != to {
			fields = append(fields, from.Name(), to.Name())
		}
	}
	return fields
}

func (r *branchReader) getHeldCollaborator(call *ast.CallExpr) (types.Object, bool) {
	field, ok := r.getCollaborator(call)
	if !ok || field == nil {
		return nil, false
	}
	named := getNamedType(field.Type())
	return field, named == nil || named.Obj().Pkg() != r.pkg.Types
}

func (r *branchReader) readOrigins() {
	for r.propagateOrigins() {
	}
}

func (r *branchReader) propagateOrigins() bool {
	changed := false
	ast.Inspect(r.function.Body, func(node ast.Node) bool {
		if r.copyOrigins(node) {
			changed = true
		}
		return true
	})
	return changed
}

func (r *branchReader) copyOrigins(node ast.Node) bool {
	switch one := node.(type) {
	case *ast.AssignStmt:
		return r.addOrigins(one.Lhs, r.getOrigins(one.Rhs...))
	case *ast.ValueSpec:
		return r.addOrigins(getNameExprs(one.Names), r.getOrigins(one.Values...))
	case *ast.RangeStmt:
		return r.addOrigins([]ast.Expr{one.Key, one.Value}, r.getOrigins(one.X))
	}
	return false
}

func (r *branchReader) addOrigins(targets []ast.Expr, from []types.Object) bool {
	changed := false
	for _, target := range targets {
		id, ok := target.(*ast.Ident)
		if !ok || id.Name == "_" {
			continue
		}
		object := r.pkg.TypesInfo.ObjectOf(id)
		for _, field := range from {
			if object != nil && !slices.Contains(r.origins[object], field) {
				r.origins[object] = append(r.origins[object], field)
				changed = true
			}
		}
	}
	return changed
}

func (r *branchReader) getOrigins(exprs ...ast.Expr) []types.Object {
	var found []types.Object
	for _, expr := range exprs {
		ast.Inspect(expr, func(node ast.Node) bool {
			for _, field := range r.getOriginsOf(node) {
				if !slices.Contains(found, field) {
					found = append(found, field)
				}
			}
			return true
		})
	}
	return found
}

func (r *branchReader) getOriginsOf(node ast.Node) []types.Object {
	switch one := node.(type) {
	case *ast.Ident:
		return r.origins[r.pkg.TypesInfo.ObjectOf(one)]
	case *ast.CallExpr:
		if field, ok := r.getHeldCollaborator(one); ok && len(one.Args) > 0 {
			return []types.Object{field}
		}
	}
	return nil
}

func getNamedType(t types.Type) *types.Named {
	if pointer, ok := types.Unalias(t).(*types.Pointer); ok {
		t = pointer.Elem()
	}
	if named, ok := types.Unalias(t).(*types.Named); ok {
		return named
	}
	return nil
}

func isDomainData(t types.Type) bool {
	for {
		switch one := types.Unalias(t).(type) {
		case *types.Pointer:
			t = one.Elem()
		case *types.Slice:
			t = one.Elem()
		case *types.Array:
			t = one.Elem()
		case *types.Map:
			t = one.Elem()
		case *types.Chan:
			t = one.Elem()
		case *types.Named:
			return isDomainNamed(one)
		default:
			return false
		}
	}
}

func isDomainNamed(named *types.Named) bool {
	pkg := named.Obj().Pkg()
	if pkg == nil || types.IsInterface(named) {
		return false
	}
	if !slices.ContainsFunc(strings.Split(pkg.Path(), "/"), func(segment string) bool { return segment == "domain" || segment == "usecase" }) {
		return false
	}
	for method := range types.NewMethodSet(types.NewPointer(named)).Methods() {
		if strings.HasPrefix(method.Obj().Name(), "Execute") {
			return false
		}
	}
	return true
}
