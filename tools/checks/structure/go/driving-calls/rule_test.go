package drivingcalls

import (
	"go/ast"
	"path/filepath"
	"slices"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

func getPortFields(file *ast.File) []string {
	var found []string
	ast.Inspect(file, func(node ast.Node) bool {
		target, is := node.(*ast.StructType)
		if !is {
			return true
		}
		for _, one := range target.Fields.List {
			callType := one.Type
			if star, is := callType.(*ast.StarExpr); is {
				callType = star.X
			}
			pos, is := callType.(*ast.SelectorExpr)
			if !is {
				continue
			}
			if from, is := pos.X.(*ast.Ident); is && load.IsPortName(from.Name) {
				for _, name := range one.Names {
					found = append(found, name.Name)
				}
			}
		}
		return true
	})
	return found
}

func getFieldCalls(file *ast.File, fields []string) []string {
	var found []string
	ast.Inspect(file, func(node ast.Node) bool {
		call, is := node.(*ast.CallExpr)
		if !is {
			return true
		}
		method, is := call.Fun.(*ast.SelectorExpr)
		if !is {
			return true
		}
		field, is := method.X.(*ast.SelectorExpr)
		if is && slices.Contains(fields, field.Sel.Name) {
			found = append(found, field.Sel.Name+"."+method.Sel.Name)
		}
		return true
	})
	return found
}

func isDrivingAdapterFile(rel string) bool {
	return load.IsAmong([]string{"adapter/cli", "adapter/window", "adapter/plugin"}, filepath.ToSlash(filepath.Dir(rel)))
}
