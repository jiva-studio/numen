package pathescape

import (
	"go/ast"
	"go/token"
	"strconv"
)

// escapeLiterals are the spellings of "the parent folder" that a hand-written test of a path compares with.
var escapeLiterals = []string{"..", "../", `..\`}

func isEscapeLiteral(expr ast.Expr) bool {
	literal, ok := ast.Unparen(expr).(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return false
	}
	value, err := strconv.Unquote(literal.Value)
	if err != nil {
		return false
	}
	for _, one := range escapeLiterals {
		if value == one {
			return true
		}
	}
	return false
}

// hasEscapeOperand reports whether an expression is, or is a concatenation with, one of the escape literals:
// ".." and ".."+string(filepath.Separator) both are.
func hasEscapeOperand(expr ast.Expr) bool {
	expr = ast.Unparen(expr)
	if isEscapeLiteral(expr) {
		return true
	}
	sum, ok := expr.(*ast.BinaryExpr)
	return ok && sum.Op == token.ADD && (hasEscapeOperand(sum.X) || hasEscapeOperand(sum.Y))
}

func isPrefixOrSuffixCall(call *ast.CallExpr) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := selector.X.(*ast.Ident)
	return ok && pkg.Name == "strings" && (selector.Sel.Name == "HasPrefix" || selector.Sel.Name == "HasSuffix")
}

// getPathEscapeTests returns the lines of a file with a comparison with an escape literal and with a
// strings.HasPrefix or strings.HasSuffix call that takes one.
func getPathEscapeTests(fset *token.FileSet, file *ast.File) (lines []int) {
	ast.Inspect(file, func(node ast.Node) bool {
		switch one := node.(type) {
		case *ast.BinaryExpr:
			if (one.Op == token.EQL || one.Op == token.NEQ) && (isEscapeLiteral(one.X) || isEscapeLiteral(one.Y)) {
				lines = append(lines, fset.Position(one.Pos()).Line)
			}
		case *ast.CallExpr:
			if isPrefixOrSuffixCall(one) && len(one.Args) == 2 && (hasEscapeOperand(one.Args[0]) || hasEscapeOperand(one.Args[1])) {
				lines = append(lines, fset.Position(one.Pos()).Line)
			}
		}
		return true
	})
	return lines
}
