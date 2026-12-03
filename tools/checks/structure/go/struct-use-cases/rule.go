// Package structusecases is the check `go/struct-use-cases`.
package structusecases

import (
	"go/ast"
	"go/types"
	"strconv"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

// maxUseCasesInStruct is the most use cases one struct holds, as fields of a use case type or as function
// fields that receive a method value of a use case. An interface of a use case package is a port its use
// cases require, and it is not a use case.
const maxUseCasesInStruct = 5

func isUseCaseType(t types.Type) bool {
	if pointer, ok := types.Unalias(t).(*types.Pointer); ok {
		t = pointer.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok || named.Obj().Pkg() == nil || types.IsInterface(named) {
		return false
	}
	path := named.Obj().Pkg().Path()
	return strings.Contains(path+"/", "/usecase/") && !load.IsUseCaseTestSupport(path)
}

// structUseCaseCount is what one walk over structs read.
type structUseCaseCount struct {
	structs  int
	useCases int
}

// crowdWalk reads the structs of one package for the use cases they hold.
type crowdWalk struct {
	pkg     *packages.Package
	holders map[*types.Var]bool
	limit   int
	found   []load.Finding
	count   structUseCaseCount
}

func (w *crowdWalk) visit(node ast.Node) bool {
	spec, ok := node.(*ast.TypeSpec)
	if !ok {
		return true
	}
	object, ok := w.pkg.TypesInfo.Defs[spec.Name].(*types.TypeName)
	if !ok || object.IsAlias() {
		return true
	}
	shape, ok := object.Type().Underlying().(*types.Struct)
	if !ok {
		return true
	}
	w.count.structs++
	inStruct := w.countUseCaseFields(shape)
	w.count.useCases += inStruct
	if inStruct > w.limit {
		w.found = append(w.found, load.NewFinding(w.pkg.Fset, spec.Name.Pos(),
			w.pkg.Types.Name()+"."+object.Name()+" holds "+strconv.Itoa(inStruct)+" use cases"))
	}
	return true
}

func (w *crowdWalk) countUseCaseFields(shape *types.Struct) int {
	inStruct := 0
	for field := range shape.Fields() {
		if isUseCaseType(field.Type()) || w.holders[field] {
			inStruct++
		}
	}
	return inStruct
}

func getCrowdedStructs(pkgs []*packages.Package, limit int) ([]load.Finding, structUseCaseCount) {
	walk := &crowdWalk{holders: getUseCaseMethodHolders(pkgs), limit: limit}
	for _, pkg := range pkgs {
		walk.pkg = pkg
		for _, file := range pkg.Syntax {
			if !ast.IsGenerated(file) {
				ast.Inspect(file, walk.visit)
			}
		}
	}
	return load.SortFindings(walk.found), walk.count
}

func Check(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	var total structUseCaseCount
	for _, dir := range load.ListWorkspaceModules(t) {
		found, count := getCrowdedStructs(load.ListProductionPackages(workspace.ListModule(t, dir)), maxUseCasesInStruct)
		total.structs += count.structs
		total.useCases += count.useCases
		for _, one := range found {
			t.Errorf("%s: %s, more than the %d a struct may hold", one.Position, one.Name, maxUseCasesInStruct)
		}
	}

	if total.structs == 0 || total.useCases == 0 {
		t.Fatalf("%d structs and %d use case fields read: the rule is checked against nothing", total.structs, total.useCases)
	}
}

func isUseCaseMethodValue(info *types.Info, expr ast.Expr) bool {
	selector, ok := ast.Unparen(expr).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	selection, ok := info.Selections[selector]
	return ok && selection.Kind() == types.MethodVal && isUseCaseType(selection.Recv())
}

func getStructField(info *types.Info, literal *ast.CompositeLit, index int, element ast.Expr) *types.Var {
	shape, ok := info.TypeOf(literal).Underlying().(*types.Struct)
	if !ok {
		return nil
	}
	if keyed, isKeyed := element.(*ast.KeyValueExpr); isKeyed {
		key, isIdent := keyed.Key.(*ast.Ident)
		if !isIdent {
			return nil
		}
		field, isVar := info.Uses[key].(*types.Var)
		if !isVar {
			return nil
		}
		return field
	}
	if index < shape.NumFields() {
		return shape.Field(index)
	}
	return nil
}

func getSelectedField(info *types.Info, selector *ast.SelectorExpr) *types.Var {
	selection, ok := info.Selections[selector]
	if !ok || selection.Kind() != types.FieldVal {
		return nil
	}
	field, isVar := selection.Obj().(*types.Var)
	if !isVar {
		return nil
	}
	return field
}

// holderWalk reads one package for the struct fields that receive a method value of a use case.
type holderWalk struct {
	info    *types.Info
	holders map[*types.Var]bool
}

func (w *holderWalk) visit(node ast.Node) bool {
	switch one := node.(type) {
	case *ast.CompositeLit:
		w.addLiteralHolders(one)
	case *ast.AssignStmt:
		w.addAssignedHolders(one)
	}
	return true
}

func (w *holderWalk) addLiteralHolders(literal *ast.CompositeLit) {
	if w.info.TypeOf(literal) == nil {
		return
	}
	for index, element := range literal.Elts {
		value := element
		if keyed, ok := element.(*ast.KeyValueExpr); ok {
			value = keyed.Value
		}
		if field := getStructField(w.info, literal, index, element); field != nil && isUseCaseMethodValue(w.info, value) {
			w.holders[field] = true
		}
	}
}

func (w *holderWalk) addAssignedHolders(assign *ast.AssignStmt) {
	for index, target := range assign.Lhs {
		selector, ok := target.(*ast.SelectorExpr)
		if !ok || index >= len(assign.Rhs) || !isUseCaseMethodValue(w.info, assign.Rhs[index]) {
			continue
		}
		if field := getSelectedField(w.info, selector); field != nil {
			w.holders[field] = true
		}
	}
}

func getUseCaseMethodHolders(pkgs []*packages.Package) map[*types.Var]bool {
	holders := map[*types.Var]bool{}
	for _, pkg := range pkgs {
		walk := &holderWalk{info: pkg.TypesInfo, holders: holders}
		for _, file := range pkg.Syntax {
			ast.Inspect(file, walk.visit)
		}
	}
	return holders
}
