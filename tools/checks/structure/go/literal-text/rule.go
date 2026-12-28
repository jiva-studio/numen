// Package literaltext is the check `go/literal-text`.
package literaltext

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

const paramsField = "Params"

// sentence is a text with a word in lower case after a space. A key has no space, and a name of a product or of a
// model starts its words with a capital letter.
var sentence = regexp.MustCompile(` \p{Ll}`)

func getKeyedStruct(t types.Type) *types.Struct {
	if t == nil {
		return nil
	}
	if pointer, ok := types.Unalias(t).(*types.Pointer); ok {
		t = pointer.Elem()
	}
	structure, ok := t.Underlying().(*types.Struct)
	if !ok {
		return nil
	}
	params := types.NewMap(types.Typ[types.String], types.Typ[types.String])
	for field := range structure.Fields() {
		if field.Name() == paramsField && types.Identical(field.Type(), params) {
			return structure
		}
	}
	return nil
}

func isSentence(info *types.Info, expr ast.Expr) bool {
	if value := info.Types[expr].Value; value != nil {
		return value.Kind() == constant.String && sentence.MatchString(constant.StringVal(value))
	}
	switch expr := expr.(type) {
	case *ast.ParenExpr:
		return isSentence(info, expr.X)
	case *ast.BinaryExpr:
		return isSentence(info, expr.X) || isSentence(info, expr.Y)
	case *ast.CallExpr:
		return isFormatCall(info, expr) && slices.ContainsFunc(expr.Args, func(arg ast.Expr) bool { return isSentence(info, arg) })
	}
	return false
}

func isFormatCall(info *types.Info, call *ast.CallExpr) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	function, ok := info.Uses[selector.Sel].(*types.Func)
	return ok && function.Pkg() != nil && function.Pkg().Path() == "fmt"
}

type textValue struct {
	target *types.Var
	value  ast.Expr
}

func (v textValue) isString() bool {
	return v.target != nil && types.Identical(v.target.Type(), types.Typ[types.String])
}

func getField(info *types.Info, name *ast.Ident) *types.Var {
	field, ok := info.Uses[name].(*types.Var)
	if !ok {
		return nil
	}
	return field
}

func listLiteralTexts(info *types.Info, literal *ast.CompositeLit) []textValue {
	structure := getKeyedStruct(info.TypeOf(literal))
	if structure == nil {
		return nil
	}
	var values []textValue
	for i, element := range literal.Elts {
		pair, isPair := element.(*ast.KeyValueExpr)
		if !isPair {
			values = append(values, textValue{target: structure.Field(i), value: element})
			continue
		}
		if key, ok := pair.Key.(*ast.Ident); ok {
			values = append(values, textValue{target: getField(info, key), value: pair.Value})
		}
	}
	return values
}

func listAssignedTexts(info *types.Info, assign *ast.AssignStmt) []textValue {
	if len(assign.Lhs) != len(assign.Rhs) {
		return nil
	}
	var values []textValue
	for i, target := range assign.Lhs {
		selector, ok := target.(*ast.SelectorExpr)
		if ok && getKeyedStruct(info.TypeOf(selector.X)) != nil {
			values = append(values, textValue{target: getField(info, selector.Sel), value: assign.Rhs[i]})
		}
	}
	return values
}

func listArgumentTexts(info *types.Info, call *ast.CallExpr) []textValue {
	signature, ok := info.TypeOf(call.Fun).(*types.Signature)
	if !ok || !hasKeyedResult(signature) {
		return nil
	}
	var values []textValue
	for i, arg := range call.Args {
		if i < signature.Params().Len() {
			values = append(values, textValue{target: signature.Params().At(i), value: arg})
		}
	}
	return values
}

func hasKeyedResult(signature *types.Signature) bool {
	for result := range signature.Results().Variables() {
		if getKeyedStruct(result.Type()) != nil {
			return true
		}
	}
	return false
}

func listTexts(info *types.Info, node ast.Node) []textValue {
	var values []textValue
	switch node := node.(type) {
	case *ast.CompositeLit:
		values = listLiteralTexts(info, node)
	case *ast.AssignStmt:
		if node.Tok == token.ASSIGN {
			values = listAssignedTexts(info, node)
		}
	case *ast.CallExpr:
		values = listArgumentTexts(info, node)
	}
	return slices.DeleteFunc(values, func(one textValue) bool { return !one.isString() })
}

func getFileLiteralTexts(pkg *packages.Package, file *ast.File) (found []load.Finding, checked int) {
	ast.Inspect(file, func(node ast.Node) bool {
		for _, one := range listTexts(pkg.TypesInfo, node) {
			checked++
			if isSentence(pkg.TypesInfo, one.value) {
				found = append(found, load.NewFinding(pkg.Fset, one.value.Pos(), one.target.Name()))
			}
		}
		return true
	})
	return found, checked
}

func getLiteralTexts(pkgs []*packages.Package) (found []load.Finding, checked int) {
	for _, pkg := range pkgs {
		if pkg.TypesInfo == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			if strings.HasSuffix(pkg.Fset.Position(file.Pos()).Filename, "_test.go") {
				continue
			}
			literals, count := getFileLiteralTexts(pkg, file)
			found = append(found, literals...)
			checked += count
		}
	}
	return slices.Compact(load.SortFindings(found)), checked
}

// Check fails on an English sentence written into a string of a type with Params: such a text is a key of the locale
// files of its owner.
func Check(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	var all []*packages.Package
	for _, dir := range load.ListWorkspaceModules(t) {
		all = append(all, workspace.ListModule(t, dir)...)
	}
	found, checked := getLiteralTexts(all)
	for _, one := range found {
		t.Errorf("%s writes a sentence into %s; send a key of the locale files, with the values in Params", one.Position, one.Name)
	}
	if checked == 0 {
		t.Fatal("no string of a type with Params found: the rule is checked against nothing")
	}
}
