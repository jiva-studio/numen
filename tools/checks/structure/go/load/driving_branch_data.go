package load

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"
)

func (r *branchReader) readTaint() {
	for r.spreadTaint() {
	}
}

func (r *branchReader) spreadTaint() bool {
	changed := false
	ast.Inspect(r.function.Body, func(node ast.Node) bool {
		if r.markFrom(node) {
			changed = true
		}
		return true
	})
	return changed
}

func (r *branchReader) markFrom(node ast.Node) bool {
	switch one := node.(type) {
	case *ast.AssignStmt:
		if slices.ContainsFunc(one.Rhs, r.isData) {
			return r.markTargets(one.Lhs)
		}
	case *ast.ValueSpec:
		if slices.ContainsFunc(one.Values, r.isData) {
			return r.markTargets(getNameExprs(one.Names))
		}
	case *ast.RangeStmt:
		if r.isData(one.X) {
			return r.markTargets([]ast.Expr{one.Key, one.Value})
		}
	}
	return false
}

func (r *branchReader) markTargets(targets []ast.Expr) bool {
	changed := false
	for _, target := range targets {
		if id, ok := target.(*ast.Ident); ok && id.Name != "_" && r.markTainted(r.pkg.TypesInfo.ObjectOf(id)) {
			changed = true
		}
	}
	return changed
}

func getNameExprs(names []*ast.Ident) []ast.Expr {
	exprs := make([]ast.Expr, len(names))
	for i, name := range names {
		exprs[i] = name
	}
	return exprs
}

func (r *branchReader) markTainted(object types.Object) bool {
	if object == nil || r.tainted[object] || isErrorType(object.Type()) || isTransportType(object.Type()) {
		return false
	}
	r.tainted[object] = true
	return true
}

func isErrorType(t types.Type) bool {
	return types.Identical(t, types.Universe.Lookup("error").Type())
}

func (r *branchReader) isData(expr ast.Expr) bool {
	if expr == nil {
		return false
	}
	found := false
	ast.Inspect(expr, func(node ast.Node) bool {
		if found || r.isGuard(node) {
			return false
		}
		found = r.isDataNode(node)
		return !found
	})
	return found
}

func (r *branchReader) isGuard(node ast.Node) bool {
	switch one := node.(type) {
	case *ast.BinaryExpr:
		return r.isAbsenceGuard(one) || r.isBoundGuard(one)
	case *ast.CallExpr:
		return r.isLookupOfTransport(one)
	}
	return false
}

func (r *branchReader) isDataNode(node ast.Node) bool {
	switch one := node.(type) {
	case *ast.Ident:
		if r.tainted[r.pkg.TypesInfo.ObjectOf(one)] {
			return true
		}
	case *ast.CallExpr:
		if _, ok := r.getCollaborator(one); ok {
			return true
		}
	}
	expr, ok := node.(ast.Expr)
	return ok && r.hasDomainType(expr)
}

func (r *branchReader) hasDomainType(expr ast.Expr) bool {
	value, ok := r.pkg.TypesInfo.Types[expr]
	return ok && value.IsValue() && value.Type != nil && isDomainData(value.Type)
}

func (r *branchReader) isActing(nodes ...ast.Node) bool {
	acting := false
	for _, root := range nodes {
		ast.Inspect(root, func(node ast.Node) bool {
			acting = acting || r.isAct(node)
			return !acting
		})
	}
	return acting
}

func (r *branchReader) isAct(node ast.Node) bool {
	switch one := node.(type) {
	case *ast.CallExpr:
		_, isCollaborator := r.getCollaborator(one)
		return isCollaborator && !r.isQuery(one)
	case *ast.GoStmt, *ast.DeferStmt, *ast.SendStmt:
		return true
	case *ast.AssignStmt:
		return slices.ContainsFunc(one.Lhs, r.isOuterState)
	case *ast.IncDecStmt:
		return r.isOuterState(one.X)
	}
	return false
}

func (r *branchReader) isAbsenceGuard(expr *ast.BinaryExpr) bool {
	if expr.Op != token.EQL && expr.Op != token.NEQ {
		return false
	}
	info := r.pkg.TypesInfo
	return info.Types[expr.X].IsNil() || info.Types[expr.Y].IsNil()
}

func (r *branchReader) isLookupOfTransport(call *ast.CallExpr) bool {
	if _, ok := r.getCollaborator(call); !ok || len(call.Args) == 0 {
		return false
	}
	return !slices.ContainsFunc(call.Args, func(arg ast.Expr) bool { return !r.isTransport(arg) })
}

func (r *branchReader) isTransport(expr ast.Expr) bool {
	for {
		inner, isWrapper := getWrapped(expr)
		if isWrapper {
			expr = inner
			continue
		}
		if call, isCall := expr.(*ast.CallExpr); isCall {
			selector, isSelector := ast.Unparen(call.Fun).(*ast.SelectorExpr)
			if !isSelector {
				return false
			}
			expr = selector.X
			continue
		}
		id, ok := expr.(*ast.Ident)
		if !ok {
			return false
		}
		object := r.pkg.TypesInfo.ObjectOf(id)
		return object != nil && isTransportType(object.Type())
	}
}

func getWrapped(expr ast.Expr) (ast.Expr, bool) {
	switch one := expr.(type) {
	case *ast.ParenExpr:
		return one.X, true
	case *ast.StarExpr:
		return one.X, true
	case *ast.SelectorExpr:
		return one.X, true
	case *ast.IndexExpr:
		return one.X, true
	}
	return nil, false
}

func isTransportType(t types.Type) bool {
	named := getNamedType(t)
	if named == nil || named.Obj().Pkg() == nil {
		return false
	}
	path := named.Obj().Pkg().Path()
	return path == "net/http" || path == "context" ||
		(strings.HasSuffix(path, "connectrpc.com/connect") && strings.HasSuffix(named.Obj().Name(), "Stream"))
}

func (r *branchReader) isBoundGuard(expr ast.Expr) bool {
	binary, ok := ast.Unparen(expr).(*ast.BinaryExpr)
	if !ok {
		return false
	}
	if binary.Op == token.LOR || binary.Op == token.LAND {
		return r.isBoundGuard(binary.X) && r.isBoundGuard(binary.Y)
	}
	return slices.Contains(comparisons, binary.Op) && (r.isMathConstant(binary.X) || r.isMathConstant(binary.Y))
}

var comparisons = []token.Token{token.LSS, token.LEQ, token.GTR, token.GEQ, token.EQL, token.NEQ}

func (r *branchReader) isMathConstant(expr ast.Expr) bool {
	selector, ok := ast.Unparen(expr).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	constant, ok := r.pkg.TypesInfo.Uses[selector.Sel].(*types.Const)
	return ok && constant.Pkg() != nil && constant.Pkg().Path() == "math"
}

func (r *branchReader) isQuery(call *ast.CallExpr) bool {
	signature, ok := types.Unalias(r.pkg.TypesInfo.TypeOf(call.Fun)).Underlying().(*types.Signature)
	if !ok || signature.Results().Len() == 0 {
		return false
	}
	for result := range signature.Results().Variables() {
		if isErrorType(result.Type()) {
			return false
		}
	}
	return true
}

func (r *branchReader) isOuterState(target ast.Expr) bool {
	for {
		inner, isWrapper := getWrapped(target)
		if isWrapper {
			target = inner
			continue
		}
		id, ok := target.(*ast.Ident)
		if !ok || id.Name == "_" {
			return false
		}
		object := r.pkg.TypesInfo.ObjectOf(id)
		return object != nil && (object == r.receiver || object.Parent() == r.pkg.Types.Scope())
	}
}
