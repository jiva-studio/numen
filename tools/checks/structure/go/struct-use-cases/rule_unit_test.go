package structusecases

import (
	"go/ast"
	"go/token"
	"go/types"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

func TestMaxUseCasesInStructConstant(t *testing.T) {
	if maxUseCasesInStruct != 5 {
		t.Fatalf("maxUseCasesInStruct = %d, want 5", maxUseCasesInStruct)
	}
}

func TestStructUseCasesDetectionAndHelpers(t *testing.T) {
	dir := load.WriteFiles(t, map[string]string{
		"usecase/alpha/uc.go": `package alpha

type One struct{}
func (*One) Run() {}

type Two struct{}
func (*Two) Run() {}

type Three struct{}
func (*Three) Run() {}

type Four struct{}
func (*Four) Run() {}

type Five struct{}
func (*Five) Run() {}

type Six struct{}
func (*Six) Run() {}

type Port interface {
	Do()
}
`,
		"usecase/alpha/alphatest/helper.go": `package alphatest

type FakeUC struct{}
func (*FakeUC) Run() {}
`,
		"other/svc.go": `package other

type Plain struct{}
func (*Plain) Run() {}
`,
		"app/app.go": `package app

import (
	"fixture/other"
	"fixture/usecase/alpha"
	"fixture/usecase/alpha/alphatest"
)

type Alias = alpha.One

type AtLimit struct {
	a *alpha.One
	b *alpha.Two
	c *alpha.Three
	d *alpha.Four
	e *alpha.Five
	p alpha.Port
	f *alphatest.FakeUC
	o *other.Plain
}

type OverLimit struct {
	a *alpha.One
	b *alpha.Two
	c *alpha.Three
	d *alpha.Four
	e *alpha.Five
	f *alpha.Six
}

type MethodHolders struct {
	fn1 func()
	fn2 func()
	fn3 func()
	fn4 func()
	fn5 func()
	fn6 func()
	otherFn func()
	x int
}

func Build(u1 *alpha.One, u2 *alpha.Two, u3 *alpha.Three, u4 *alpha.Four, u5 *alpha.Five, u6 *alpha.Six, p *other.Plain) MethodHolders {
	// Keyed literal + non-struct literal + method value assignment.
	_ = []int{1, 2}
	_ = map[int]int{1: 2}
	h := MethodHolders{
		fn1: u1.Run,
		fn2: (u2.Run),
		otherFn: p.Run,
		x: 1,
	}
	// Positional literal.
	_ = MethodHolders{u1.Run, u2.Run, u3.Run, u4.Run, u5.Run, u6.Run, p.Run, 0}
	// Assignments: non-selector LHS, multi-value RHS mismatch, non-method-value RHS, method-value RHS.
	local := 0
	local, h.fn3 = 1, u3.Run
	_ = local
	h.fn4 = u4.Run
	h.fn5 = u5.Run
	h.fn6 = u6.Run
	h.otherFn = p.Run
	return h
}
`,
	})

	pkgs := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")
	found, count := getCrowdedStructs(pkgs, maxUseCasesInStruct)

	// Expect OverLimit and MethodHolders (both hold 6 use cases), NOT AtLimit (holds 5) or Alias.
	if len(found) != 2 {
		t.Fatalf("getCrowdedStructs() = %+v (len %d), want 2 findings", found, len(found))
	}
	if count.structs < 10 {
		t.Fatalf("count.structs = %d, want >= 10", count.structs)
	}
	if count.useCases < 17 {
		t.Fatalf("count.useCases = %d, want >= 17", count.useCases)
	}

	// Nil pkg / builtin type checks for isUseCaseType.
	if isUseCaseType(types.Universe.Lookup("error").Type()) {
		t.Error("isUseCaseType(error) = true, want false")
	}
	if isUseCaseType(types.Typ[types.Int]) {
		t.Error("isUseCaseType(int) = true, want false")
	}

	// Direct edge-case tests for helper functions.
	emptyInfo := &types.Info{
		Types:      map[ast.Expr]types.TypeAndValue{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
		Uses:       map[*ast.Ident]types.Object{},
		Defs:       map[*ast.Ident]types.Object{},
	}
	// Non-selector expr -> false.
	if isUseCaseMethodValue(emptyInfo, &ast.Ident{Name: "x"}) {
		t.Error("isUseCaseMethodValue(ident) = true, want false")
	}
	// Selector without selection -> false.
	sel := &ast.SelectorExpr{X: &ast.Ident{Name: "a"}, Sel: &ast.Ident{Name: "b"}}
	if isUseCaseMethodValue(emptyInfo, sel) {
		t.Error("isUseCaseMethodValue(no selection) = true, want false")
	}
	// getSelectedField without selection -> nil.
	if getSelectedField(emptyInfo, sel) != nil {
		t.Error("getSelectedField(no selection) != nil")
	}
	// addLiteralHolders with untyped literal -> does not panic.
	w := &holderWalk{info: emptyInfo, holders: map[*types.Var]bool{}}
	w.addLiteralHolders(&ast.CompositeLit{Elts: []ast.Expr{&ast.Ident{Name: "x"}}})
	if len(w.holders) != 0 {
		t.Fatalf("holders = %d, want 0", len(w.holders))
	}

	// getStructField boundary: index == shape.NumFields() -> nil, non-ident key -> nil, non-var ident -> nil.
	st := types.NewStruct([]*types.Var{
		types.NewField(token.NoPos, nil, "A", types.Typ[types.Int], false),
	}, nil)
	lit := &ast.CompositeLit{}
	emptyInfo.Types[lit] = types.TypeAndValue{Type: st}
	if getStructField(emptyInfo, lit, 1, &ast.Ident{Name: "v"}) != nil {
		t.Error("getStructField(index == NumFields) != nil")
	}
	if getStructField(emptyInfo, lit, 0, &ast.KeyValueExpr{Key: &ast.BasicLit{Value: "0"}, Value: &ast.Ident{Name: "v"}}) != nil {
		t.Error("getStructField(non-ident key) != nil")
	}
	nonVarIdent := &ast.Ident{Name: "T"}
	emptyInfo.Uses[nonVarIdent] = types.NewTypeName(token.NoPos, nil, "T", types.Typ[types.Int])
	if getStructField(emptyInfo, lit, 0, &ast.KeyValueExpr{Key: nonVarIdent, Value: &ast.Ident{Name: "v"}}) != nil {
		t.Error("getStructField(non-var key) != nil")
	}

	// addAssignedHolders with index >= len(Rhs) (e.g. a.x, b.y = f()) -> skips cleanly.
	assign := &ast.AssignStmt{
		Lhs: []ast.Expr{sel, sel},
		Rhs: []ast.Expr{&ast.CallExpr{Fun: &ast.Ident{Name: "f"}}},
	}
	w.addAssignedHolders(assign)
	if len(w.holders) != 0 {
		t.Fatalf("holders after multi-lhs assign = %d, want 0", len(w.holders))
	}

	// Verify crowdWalk ignores non-struct types and missing defs.
	var appPkg *packages.Package
	for _, p := range pkgs {
		if p.Name == "app" {
			appPkg = p
		}
	}
	if appPkg == nil {
		t.Fatal("app package not loaded")
	}
	cw := &crowdWalk{pkg: appPkg, holders: map[*types.Var]bool{}, limit: 5}
	if !cw.visit(&ast.TypeSpec{Name: &ast.Ident{Name: "Missing"}}) {
		t.Error("crowdWalk.visit(missing def) returned false, want true")
	}
}
