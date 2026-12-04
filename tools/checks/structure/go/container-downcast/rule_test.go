package containerdowncast

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

func findPluginDowncasts(dir string) ([]string, int, error) {
	entries, err := load.ReadTree(dir)
	if err != nil {
		return nil, 0, err
	}
	files := make([]string, 0, len(entries))
	for _, entry := range entries {
		if strings.HasSuffix(entry.Path, ".go") {
			files = append(files, filepath.Join(dir, entry.Path))
		}
	}
	var wrong []string
	read := 0
	fset := token.NewFileSet()
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		node, err := parser.ParseFile(fset, file, nil, 0)
		if err != nil {
			return nil, read, err
		}
		read++
		ast.Inspect(node, func(n ast.Node) bool {
			assertion, ok := n.(*ast.TypeAssertExpr)
			if !ok {
				return true
			}
			star, ok := assertion.Type.(*ast.StarExpr)
			if !ok {
				return true
			}
			sel, ok := star.X.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "plugin" {
				wrong = append(wrong, filepath.Base(file)+": assertion to *plugin."+sel.Sel.Name)
			}
			return true
		})
	}
	return wrong, read, nil
}
