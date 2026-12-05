package testenvinprod

import (
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"
)

// testEnvPrefix starts the names of the variables a test sets. A release binary that reads one lets the
// environment of a user switch it to the stand-in of a test.
const testEnvPrefix = "NUMEN_TEST_"

// debugTag is the build tag of the files that only a debug build holds.
const debugTag = "numen_debug"

func listProductionTrees(root string) ([]string, error) {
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
		tree := filepath.ToSlash(filepath.Clean(one.Path))
		for _, area := range []string{"libs/", "plugins/", "apps/"} {
			if strings.HasPrefix(tree, area) {
				trees = append(trees, tree)
			}
		}
	}
	slices.Sort(trees)
	return trees, nil
}

func isSkippedDir(name string) bool {
	return name == "node_modules" || name == "testdata" || strings.HasPrefix(name, ".")
}

func getTestEnvLiterals(root string, trees []string) (found []string, files int, err error) {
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
			if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
				return nil
			}
			fset := token.NewFileSet()
			file, parseErr := parser.ParseFile(fset, filepath.Join(root, filepath.FromSlash(rel)), nil, parser.ParseComments|parser.SkipObjectResolution)
			if parseErr != nil {
				return parseErr
			}
			files++
			if isDebugOnly(file) {
				return nil
			}
			ast.Inspect(file, func(node ast.Node) bool {
				literal, ok := node.(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					return true
				}
				value, unquoteErr := strconv.Unquote(literal.Value)
				if unquoteErr == nil && strings.HasPrefix(value, testEnvPrefix) {
					found = append(found, rel+":"+strconv.Itoa(fset.Position(literal.Pos()).Line)+" holds the name "+value+" in a file without the "+debugTag+" build tag")
				}
				return true
			})
			return nil
		})
		if walkErr != nil {
			return nil, 0, walkErr
		}
	}
	slices.Sort(found)
	return found, files, nil
}

func isDebugOnly(file *ast.File) bool {
	for _, group := range file.Comments {
		if group.End() > file.Package {
			break
		}
		for _, comment := range group.List {
			if !constraint.IsGoBuild(comment.Text) {
				continue
			}
			expr, err := constraint.Parse(comment.Text)
			if err != nil {
				return false
			}
			return !holdsWithoutDebugTag(expr)
		}
	}
	return false
}

func holdsWithoutDebugTag(expr constraint.Expr) bool {
	seen := map[string]bool{}
	listTags(expr, seen)
	delete(seen, debugTag)
	tags := slices.Sorted(maps.Keys(seen))
	for assignment := range 1 << len(tags) {
		if expr.Eval(func(tag string) bool {
			index := slices.Index(tags, tag)
			return index >= 0 && assignment&(1<<index) != 0
		}) {
			return true
		}
	}
	return false
}

func listTags(expr constraint.Expr, seen map[string]bool) {
	switch node := expr.(type) {
	case *constraint.AndExpr:
		listTags(node.X, seen)
		listTags(node.Y, seen)
	case *constraint.OrExpr:
		listTags(node.X, seen)
		listTags(node.Y, seen)
	case *constraint.NotExpr:
		listTags(node.X, seen)
	case *constraint.TagExpr:
		seen[node.Tag] = true
	}
}
