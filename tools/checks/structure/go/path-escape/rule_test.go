package pathescape

import (
	"go/ast"
	"go/token"
	"slices"
	"strconv"
)

func isEscapeLiteral(expr ast.Expr) bool {
	literal, ok := ast.Unparen(expr).(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return false
	}
	value, err := strconv.Unquote(literal.Value)
	if err != nil {
		return false
	}
	return slices.Contains([]string{"..", "../", `..\`}, value)
}

func hasEscapeOperand(expr ast.Expr) bool {
	expr = ast.Unparen(expr)
	if isEscapeLiteral(expr) {
		return true
	}
	sum, ok := expr.(*ast.BinaryExpr)
	return ok && sum.Op == token.ADD && (hasEscapeOperand(sum.X) || hasEscapeOperand(sum.Y))
}

func isEscapeStringCall(call *ast.CallExpr, stringsName string) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := selector.X.(*ast.Ident)
	if !ok || pkg.Name != stringsName {
		return false
	}
	return selector.Sel.Name == "HasPrefix" || selector.Sel.Name == "HasSuffix" || selector.Sel.Name == "Contains"
}

func getPathEscapeTests(fset *token.FileSet, file *ast.File) (lines []int) {
	stringsName := getStringsName(file)
	ast.Inspect(file, func(node ast.Node) bool {
		switch one := node.(type) {
		case *ast.BinaryExpr:
			if (one.Op == token.EQL || one.Op == token.NEQ) && (isEscapeLiteral(one.X) || isEscapeLiteral(one.Y)) {
				lines = append(lines, fset.Position(one.Pos()).Line)
			}
		case *ast.CallExpr:
			if isEscapeStringCall(one, stringsName) && len(one.Args) == 2 && (hasEscapeOperand(one.Args[0]) || hasEscapeOperand(one.Args[1])) {
				lines = append(lines, fset.Position(one.Pos()).Line)
			}
		}
		return true
	})
	return lines
}

func getStringsName(file *ast.File) string {
	for _, spec := range file.Imports {
		if spec.Path.Value != `"strings"` {
			continue
		}
		if spec.Name != nil {
			return spec.Name.Name
		}
		return "strings"
	}
	return "strings"
}
