package ownersentinel

import (
	"go/ast"
	"go/token"
	"strconv"
)

const appOwnerName = "AppOwner"

func isAppOwnerOperand(expr ast.Expr) bool {
	switch one := ast.Unparen(expr).(type) {
	case *ast.Ident:
		return one.Name == appOwnerName
	case *ast.SelectorExpr:
		return one.Sel.Name == appOwnerName
	case *ast.BasicLit:
		if one.Kind != token.STRING {
			return false
		}
		value, err := strconv.Unquote(one.Value)
		return err == nil && value == "app"
	}
	return false
}

func getOwnerComparisons(fset *token.FileSet, file *ast.File) (lines []int) {
	ast.Inspect(file, func(node ast.Node) bool {
		switch one := node.(type) {
		case *ast.BinaryExpr:
			if (one.Op == token.EQL || one.Op == token.NEQ) && (isAppOwnerOperand(one.X) || isAppOwnerOperand(one.Y)) {
				lines = append(lines, fset.Position(one.Pos()).Line)
			}
		case *ast.SwitchStmt:
			if one.Tag != nil && isAppOwnerOperand(one.Tag) {
				lines = append(lines, fset.Position(one.Tag.Pos()).Line)
			}
		case *ast.CaseClause:
			for _, expr := range one.List {
				if isAppOwnerOperand(expr) {
					lines = append(lines, fset.Position(expr.Pos()).Line)
				}
			}
		}
		return true
	})
	return lines
}
