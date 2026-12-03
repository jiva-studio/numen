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
	ast.Inspect(r.function.Body, func(node ast.Node) bool {
		if kind, over := r.readBranch(node); over != nil {
			found = append(found, NewFinding(r.pkg.Fset, node.Pos(), r.function.Name.Name+" "+kind+" over "+types.ExprString(over)))
		}
		return true
	})
	return found
}

func (r *branchReader) readBranch(node ast.Node) (kind string, over ast.Expr) {
	switch one := node.(type) {
	case *ast.IfStmt:
		if r.isDecidingIf(one) {
			return "if", one.Cond
		}
	case *ast.SwitchStmt:
		return "switch", r.getDecidingSwitch(one)
	case *ast.TypeSwitchStmt:
		return "switch", r.getDecidingTypeSwitch(one)
	case *ast.RangeStmt:
		if r.isData(one.X) && r.isActing(one.Body) {
			return "range", one.X
		}
	}
	return "", nil
}

func (r *branchReader) isDecidingIf(statement *ast.IfStmt) bool {
	if !r.isData(statement.Cond) || isBracket(statement) {
		return false
	}
	body := []ast.Node{statement.Body}
	if block, ok := statement.Else.(*ast.BlockStmt); ok {
		body = append(body, block)
	}
	return r.isActing(body...) || isDrop(statement.Body.List) || isDropElse(statement.Else)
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
		if caseClause, isCase := clause.(*ast.CaseClause); isCase {
			if one := r.getDataIn(caseClause.List); one != nil {
				return one
			}
		}
	}
	return nil
}

func (r *branchReader) getDataIn(exprs []ast.Expr) ast.Expr {
	for _, one := range exprs {
		if r.isData(one) {
			return one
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

func (r *branchReader) getDecidingSwitch(statement *ast.SwitchStmt) ast.Expr {
	if over := r.getSwitchData(statement); over != nil && (r.isActing(statement.Body) || hasDropClause(statement)) {
		return over
	}
	return nil
}

func (r *branchReader) getDecidingTypeSwitch(statement *ast.TypeSwitchStmt) ast.Expr {
	if over := getTypeSwitchSubject(statement.Assign); over != nil && r.isData(over) && r.isActing(statement.Body) {
		return over
	}
	return nil
}
