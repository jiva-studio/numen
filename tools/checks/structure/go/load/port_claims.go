package load

import (
	"go/ast"
	"go/token"
	"slices"
)

// GetClaimedPorts returns the names of the ports a file claims to satisfy with `var _ port.X = …`, at package level and
// inside functions.
func GetClaimedPorts(file *ast.File) []string {
	var target []string
	ast.Inspect(file, func(node ast.Node) bool {
		decl, is := node.(*ast.GenDecl)
		if !is || decl.Tok != token.VAR {
			return true
		}
		for _, spec := range decl.Specs {
			if name := getClaimedPort(spec); name != "" {
				target = append(target, name)
			}
		}
		return true
	})
	return target
}

func getClaimedPort(spec ast.Spec) string {
	named, is := spec.(*ast.ValueSpec)
	if !is || !slices.ContainsFunc(named.Names, func(one *ast.Ident) bool { return one.Name == "_" }) {
		return ""
	}
	port, is := named.Type.(*ast.SelectorExpr)
	if !is {
		return ""
	}
	if from, is := port.X.(*ast.Ident); !is || !IsPortName(from.Name) {
		return ""
	}
	return port.Sel.Name
}
