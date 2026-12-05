package testskip

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"
)

var issueReference = regexp.MustCompile(`#\d+`)

func isSkipMethod(name string) bool {
	return name == "Skip" || name == "Skipf" || name == "SkipNow"
}

func isTestingType(expr ast.Expr, alias string) bool {
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	selector, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := selector.X.(*ast.Ident)
	return ok && pkg.Name == alias && slices.Contains([]string{"T", "B", "F", "TB"}, selector.Sel.Name)
}

func listTestingNames(fn *ast.FuncType, alias string) []string {
	var names []string
	for _, field := range fn.Params.List {
		if !isTestingType(field.Type, alias) {
			continue
		}
		for _, name := range field.Names {
			names = append(names, name.Name)
		}
	}
	return names
}

func isCondition(node ast.Node) bool {
	switch node.(type) {
	case *ast.IfStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt:
		return true
	}
	return false
}

func getTestingAlias(file *ast.File) string {
	for _, one := range file.Imports {
		if one.Path.Value != `"testing"` {
			continue
		}
		if one.Name == nil {
			return "testing"
		}
		if one.Name.Name == "." || one.Name.Name == "_" {
			return ""
		}
		return one.Name.Name
	}
	return ""
}

func listBareSkips(file *ast.File, fset *token.FileSet) []int {
	alias := getTestingAlias(file)
	var lines []int
	var stack []ast.Node
	ast.Inspect(file, func(node ast.Node) bool {
		if node == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		stack = append(stack, node)
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || !isSkipMethod(selector.Sel.Name) {
			return true
		}
		receiver, ok := selector.X.(*ast.Ident)
		if !ok {
			return true
		}
		if isTestingValue(stack, receiver.Name, alias) && (!isGuarded(stack) || namesIssue(call)) {
			lines = append(lines, fset.Position(call.Pos()).Line)
		}
		return true
	})
	return lines
}

func namesIssue(call *ast.CallExpr) bool {
	for _, arg := range call.Args {
		if lit, ok := arg.(*ast.BasicLit); ok && lit.Kind == token.STRING && issueReference.MatchString(lit.Value) {
			return true
		}
	}
	return false
}

func isTestingValue(stack []ast.Node, name, alias string) bool {
	for _, node := range stack {
		switch fn := node.(type) {
		case *ast.FuncDecl:
			if slices.Contains(listTestingNames(fn.Type, alias), name) {
				return true
			}
		case *ast.FuncLit:
			if slices.Contains(listTestingNames(fn.Type, alias), name) {
				return true
			}
		}
	}
	return false
}

func isGuarded(stack []ast.Node) bool {
	return slices.ContainsFunc(stack, isCondition)
}

func listModuleTrees(root string) ([]string, error) {
	raw, err := os.ReadFile(filepath.Join(root, "go.work"))
	if err != nil {
		return nil, err
	}
	work, err := modfile.ParseWork("go.work", raw, nil)
	if err != nil {
		return nil, err
	}
	var trees []string
	for _, one := range work.Use {
		trees = append(trees, filepath.ToSlash(filepath.Clean(one.Path)))
	}
	slices.Sort(trees)
	return trees, nil
}

func isSkippedDir(name string) bool {
	return name == "node_modules" || name == "testdata" || strings.HasPrefix(name, ".")
}

// scan is what a walk over the test files of the trees found: the skips no condition guards and how many files it read.
type scan struct {
	found []string
	files int
}

func listBareTestSkips(root string, trees []string) (scan, error) {
	var out scan
	fsys := os.DirFS(root)
	for _, tree := range trees {
		walkErr := fs.WalkDir(fsys, tree, func(rel string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if rel == tree {
					return nil
				}
				if _, statErr := fs.Stat(fsys, path.Join(rel, "go.mod")); isSkippedDir(entry.Name()) || statErr == nil {
					return fs.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(rel, "_test.go") {
				return nil
			}
			fset := token.NewFileSet()
			file, parseErr := parser.ParseFile(fset, filepath.Join(root, filepath.FromSlash(rel)), nil, parser.SkipObjectResolution)
			if parseErr != nil {
				return parseErr
			}
			out.files++
			for _, line := range listBareSkips(file, fset) {
				out.found = append(out.found, rel+":"+strconv.Itoa(line)+" skips a test outside an if or a switch, or names an issue: a skip waits on the machine, or the test is deleted")
			}
			return nil
		})
		if walkErr != nil {
			return scan{}, walkErr
		}
	}
	return out, nil
}
