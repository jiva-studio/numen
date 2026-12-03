package load

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

// BranchScope names the packages whose functions decode, call and encode: the window adapters, the host
// adapters of the plugin adapter, the wire library of the adapters, and the wire packages of a plugin. The service package
// of a plugin is its composition root and is not read.
type BranchScope struct {
	kernelRoot    string
	pluginsPrefix string
	repo          string
}

// NewBranchScope reads the packages below kernelRoot and below pluginsPrefix; a type declared below repo is a
// collaborator when a function calls a method of it.
func NewBranchScope(kernelRoot, pluginsPrefix, repo string) BranchScope {
	return BranchScope{kernelRoot: kernelRoot, pluginsPrefix: pluginsPrefix, repo: repo}
}

func (s BranchScope) HasPackage(path string) bool {
	if IsInLayer(path, s.kernelRoot, "adapter/window") || IsInLayer(path, s.kernelRoot, "internal/adapterlib/wire") {
		return true
	}
	if host, ok := strings.CutPrefix(path, s.kernelRoot+"/adapter/plugin/"); ok {
		return strings.HasPrefix(host, "host")
	}
	rest, ok := strings.CutPrefix(path, s.pluginsPrefix)
	if !ok {
		return false
	}
	_, below, ok := strings.Cut(rest, "/backend/")
	return ok && IsWithin(below, "wire")
}

// ListBranchesOverData returns each if, switch and range of a function in the scope whose condition, tag or
// iterated value is a domain value, a use case result or the answer of a collaborator, and whose body calls a
// collaborator or changes state the function does not own: copying fields and mapping an error to a code do neither.
// The count is the functions read.
func ListBranchesOverData(pkgs []*packages.Package, scope BranchScope) (found []Finding, functions int) {
	for _, pkg := range pkgs {
		if !scope.HasPackage(pkg.PkgPath) {
			continue
		}
		for _, function := range listBodies(pkg) {
			functions++
			found = append(found, newBranchReader(pkg, scope, function).listBranches()...)
		}
	}
	return SortFindings(found), functions
}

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

func listBodies(pkg *packages.Package) []*ast.FuncDecl {
	var found []*ast.FuncDecl
	for _, file := range pkg.Syntax {
		for _, declaration := range file.Decls {
			if function, ok := declaration.(*ast.FuncDecl); ok && function.Body != nil {
				found = append(found, function)
			}
		}
	}
	return found
}

type branchReader struct {
	pkg      *packages.Package
	scope    BranchScope
	function *ast.FuncDecl
	receiver types.Object
	tainted  map[types.Object]bool
	origins  map[types.Object][]types.Object
}

func newBranchReader(pkg *packages.Package, scope BranchScope, function *ast.FuncDecl) *branchReader {
	reader := &branchReader{pkg: pkg, scope: scope, function: function, tainted: map[types.Object]bool{}, origins: map[types.Object][]types.Object{}}
	if function.Recv != nil && len(function.Recv.List) > 0 && len(function.Recv.List[0].Names) > 0 {
		reader.receiver = pkg.TypesInfo.Defs[function.Recv.List[0].Names[0]]
	}
	return reader
}

func (r *branchReader) listBranches() []Finding {
	r.readTaint()
	var found []Finding
	add := func(node ast.Node, kind string, over ast.Expr) {
		found = append(found, NewFinding(r.pkg.Fset, node.Pos(), r.function.Name.Name+" "+kind+" over "+types.ExprString(over)))
	}
	ast.Inspect(r.function.Body, func(node ast.Node) bool {
		switch one := node.(type) {
		case *ast.IfStmt:
			body := []ast.Node{one.Body}
			if block, ok := one.Else.(*ast.BlockStmt); ok {
				body = append(body, block)
			}
			if r.isData(one.Cond) && !isBracket(one) && (r.isActing(body...) || isDrop(one.Body.List) || isDropElse(one.Else)) {
				add(one, "if", one.Cond)
			}
		case *ast.SwitchStmt:
			if over := r.getSwitchData(one); over != nil && (r.isActing(one.Body) || hasDropClause(one)) {
				add(one, "switch", over)
			}
		case *ast.TypeSwitchStmt:
			if over := getTypeSwitchSubject(one.Assign); over != nil && r.isData(over) && r.isActing(one.Body) {
				add(one, "switch", over)
			}
		case *ast.RangeStmt:
			if r.isData(one.X) && r.isActing(one.Body) {
				add(one, "range", one.X)
			}
		}
		return true
	})
	return found
}

func isDrop(statements []ast.Stmt) bool {
	if len(statements) != 1 {
		return false
	}
	branch, ok := statements[0].(*ast.BranchStmt)
	return ok && branch.Tok == token.CONTINUE
}

func isDropElse(statement ast.Stmt) bool {
	block, ok := statement.(*ast.BlockStmt)
	return ok && isDrop(block.List)
}

func hasDropClause(statement *ast.SwitchStmt) bool {
	return slices.ContainsFunc(statement.Body.List, func(clause ast.Stmt) bool {
		caseClause, ok := clause.(*ast.CaseClause)
		return ok && isDrop(caseClause.Body)
	})
}

func isBracket(statement *ast.IfStmt) bool {
	if statement.Else != nil || len(statement.Body.List) == 0 {
		return false
	}
	return !slices.ContainsFunc(statement.Body.List, func(one ast.Stmt) bool { _, ok := one.(*ast.DeferStmt); return !ok })
}

func (r *branchReader) getSwitchData(statement *ast.SwitchStmt) ast.Expr {
	if statement.Tag != nil && r.isData(statement.Tag) {
		return statement.Tag
	}
	for _, clause := range statement.Body.List {
		caseClause, isCase := clause.(*ast.CaseClause)
		if !isCase {
			continue
		}
		for _, one := range caseClause.List {
			if r.isData(one) {
				return one
			}
		}
	}
	return nil
}

func getTypeSwitchSubject(assign ast.Stmt) ast.Expr {
	var expr ast.Expr
	switch one := assign.(type) {
	case *ast.AssignStmt:
		expr = one.Rhs[0]
	case *ast.ExprStmt:
		expr = one.X
	}
	if assertion, ok := expr.(*ast.TypeAssertExpr); ok {
		return assertion.X
	}
	return nil
}

func (r *branchReader) readTaint() {
	info := r.pkg.TypesInfo
	for changed := true; changed; {
		changed = false
		mark := func(targets []ast.Expr) {
			for _, target := range targets {
				if id, ok := target.(*ast.Ident); ok && id.Name != "_" && r.markTainted(info.ObjectOf(id)) {
					changed = true
				}
			}
		}
		ast.Inspect(r.function.Body, func(node ast.Node) bool {
			switch one := node.(type) {
			case *ast.AssignStmt:
				if slices.ContainsFunc(one.Rhs, r.isData) {
					mark(one.Lhs)
				}
			case *ast.ValueSpec:
				if slices.ContainsFunc(one.Values, r.isData) {
					targets := make([]ast.Expr, len(one.Names))
					for i, name := range one.Names {
						targets[i] = name
					}
					mark(targets)
				}
			case *ast.RangeStmt:
				if r.isData(one.X) {
					mark([]ast.Expr{one.Key, one.Value})
				}
			}
			return true
		})
	}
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
	info := r.pkg.TypesInfo
	found := false
	ast.Inspect(expr, func(node ast.Node) bool {
		if found {
			return false
		}
		switch one := node.(type) {
		case *ast.BinaryExpr:
			if r.isAbsenceGuard(one) || r.isBoundGuard(one) {
				return false
			}
		case *ast.Ident:
			found = r.tainted[info.ObjectOf(one)]
		case *ast.CallExpr:
			if r.isLookupOfTransport(one) {
				return false
			}
			_, found = r.getCollaborator(one)
		}
		if one, ok := node.(ast.Expr); ok && !found {
			if value, ok := info.Types[one]; ok && value.IsValue() && value.Type != nil && isDomainData(value.Type) {
				found = true
			}
		}
		return !found
	})
	return found
}

func (r *branchReader) isActing(nodes ...ast.Node) bool {
	acting := false
	for _, root := range nodes {
		ast.Inspect(root, func(node ast.Node) bool {
			if acting {
				return false
			}
			switch one := node.(type) {
			case *ast.CallExpr:
				_, isCollaborator := r.getCollaborator(one)
				acting = isCollaborator && !r.isQuery(one)
			case *ast.GoStmt, *ast.DeferStmt, *ast.SendStmt:
				acting = true
			case *ast.AssignStmt:
				acting = slices.ContainsFunc(one.Lhs, r.isOuterState)
			case *ast.IncDecStmt:
				acting = r.isOuterState(one.X)
			}
			return !acting
		})
	}
	return acting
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
		switch one := expr.(type) {
		case *ast.ParenExpr:
			expr = one.X
		case *ast.StarExpr:
			expr = one.X
		case *ast.SelectorExpr:
			expr = one.X
		case *ast.IndexExpr:
			expr = one.X
		case *ast.CallExpr:
			selector, ok := ast.Unparen(one.Fun).(*ast.SelectorExpr)
			if !ok {
				return false
			}
			expr = selector.X
		case *ast.Ident:
			object := r.pkg.TypesInfo.ObjectOf(one)
			if object == nil {
				return false
			}
			return isTransportType(object.Type())
		default:
			return false
		}
	}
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
	switch binary.Op {
	case token.LOR, token.LAND:
		return r.isBoundGuard(binary.X) && r.isBoundGuard(binary.Y)
	case token.LSS, token.LEQ, token.GTR, token.GEQ, token.EQL, token.NEQ:
		return r.isMathConstant(binary.X) || r.isMathConstant(binary.Y)
	}
	return false
}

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
		switch one := target.(type) {
		case *ast.ParenExpr:
			target = one.X
		case *ast.StarExpr:
			target = one.X
		case *ast.SelectorExpr:
			target = one.X
		case *ast.IndexExpr:
			target = one.X
		case *ast.Ident:
			object := r.pkg.TypesInfo.ObjectOf(one)
			if object == nil || one.Name == "_" {
				return false
			}
			return object == r.receiver || object.Parent() == r.pkg.Types.Scope()
		default:
			return false
		}
	}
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
	switch selection.Kind() {
	case types.MethodVal:
		if r.isReceiver(selector.X) || !r.isRepositoryBehavior(selection.Recv()) {
			return nil, false
		}
		return r.getHeldField(selector.X), true
	case types.FieldVal:
		signature, ok := types.Unalias(selection.Obj().Type()).(*types.Signature)
		if !ok || !isContextFirst(signature) {
			return nil, false
		}
		return selection.Obj(), true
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
				if selection := r.pkg.TypesInfo.Selections[one]; selection != nil && selection.Kind() == types.FieldVal {
					return selection.Obj()
				}
				return nil
			}
			expr = one.X
		default:
			return nil
		}
	}
}

func (r *branchReader) getSequenceFinding() (Finding, bool) {
	r.readOrigins()
	var fields []string
	ast.Inspect(r.function.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		to, ok := r.getHeldCollaborator(call)
		if !ok {
			return true
		}
		selector, isSelector := ast.Unparen(call.Fun).(*ast.SelectorExpr)
		if !isSelector {
			return true
		}
		sources := append(slices.Clone(call.Args), selector.X)
		for _, from := range r.getOrigins(sources...) {
			if from != to {
				fields = append(fields, from.Name(), to.Name())
			}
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

func (r *branchReader) getHeldCollaborator(call *ast.CallExpr) (types.Object, bool) {
	field, ok := r.getCollaborator(call)
	if !ok || field == nil {
		return nil, false
	}
	named := getNamedType(field.Type())
	return field, named == nil || named.Obj().Pkg() != r.pkg.Types
}

func (r *branchReader) readOrigins() {
	for changed := true; changed; {
		changed = false
		mark := func(targets []ast.Expr, from []types.Object) {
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
		}
		ast.Inspect(r.function.Body, func(node ast.Node) bool {
			switch one := node.(type) {
			case *ast.AssignStmt:
				mark(one.Lhs, r.getOrigins(one.Rhs...))
			case *ast.ValueSpec:
				targets := make([]ast.Expr, len(one.Names))
				for i, name := range one.Names {
					targets[i] = name
				}
				mark(targets, r.getOrigins(one.Values...))
			case *ast.RangeStmt:
				mark([]ast.Expr{one.Key, one.Value}, r.getOrigins(one.X))
			}
			return true
		})
	}
}

func (r *branchReader) getOrigins(exprs ...ast.Expr) []types.Object {
	var found []types.Object
	add := func(field types.Object) {
		if !slices.Contains(found, field) {
			found = append(found, field)
		}
	}
	for _, expr := range exprs {
		ast.Inspect(expr, func(node ast.Node) bool {
			switch one := node.(type) {
			case *ast.Ident:
				for _, field := range r.origins[r.pkg.TypesInfo.ObjectOf(one)] {
					add(field)
				}
			case *ast.CallExpr:
				if field, ok := r.getHeldCollaborator(one); ok && len(one.Args) > 0 {
					add(field)
				}
			}
			return true
		})
	}
	return found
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
