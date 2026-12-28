package chunkassembly

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

func listCutParts() []string {
	return []string{
		"chunking.CutNotes", "chunking.NewCutNotes", "chunking.Sizes", "chunking.Legibility",
		"indexing.Index", "indexing.NewIndex",
	}
}

func getCutPackages(file *ast.File) map[string]string {
	packages := map[string]string{}
	for _, spec := range file.Imports {
		imported, err := strconv.Unquote(spec.Path.Value)
		if err != nil || imported != load.CoreImportPath+"/domain/chunking" && imported != load.CoreImportPath+"/usecase/indexing" {
			continue
		}
		name := path.Base(imported)
		if spec.Name != nil {
			packages[spec.Name.Name] = name
			continue
		}
		packages[name] = name
	}
	return packages
}

func getAssembly(expr ast.Expr, packages map[string]string) string {
	selector, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	of, ok := selector.X.(*ast.Ident)
	if !ok {
		return ""
	}
	if of.Name == "db" && selector.Sel.Name == "Notes" {
		return "takes db.Notes()"
	}
	name := packages[of.Name] + "." + selector.Sel.Name
	if !slices.Contains(listCutParts(), name) {
		return ""
	}
	return "makes " + name
}

func getFileAssemblies(fset *token.FileSet, file *ast.File, rel string) []string {
	packages := getCutPackages(file)
	var found []string
	ast.Inspect(file, func(node ast.Node) bool {
		var made ast.Expr
		switch one := node.(type) {
		case *ast.CallExpr:
			made = one.Fun
		case *ast.CompositeLit:
			made = one.Type
		default:
			return true
		}
		if assembly := getAssembly(made, packages); assembly != "" {
			found = append(found, fmt.Sprintf("%s:%d %s", rel, fset.Position(node.Pos()).Line, assembly))
		}
		return true
	})
	return found
}

func findCutAssemblies(root string) (outside, inside []string, err error) {
	err = filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") {
			return err
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		fset := token.NewFileSet()
		parsed, err := parser.ParseFile(fset, file, nil, 0)
		if err != nil {
			return err
		}
		found := getFileAssemblies(fset, parsed, rel)
		if strings.HasPrefix(rel, "container/") {
			inside = append(inside, found...)
			return nil
		}
		outside = append(outside, found...)
		return nil
	})
	return outside, inside, err
}
