// Package testskip is the check `go/test-skip`.
package testskip

import (
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/mod/modfile"
	"golang.org/x/tools/go/packages"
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

func listBareSkips(file *ast.File, fset *token.FileSet, info *types.Info) []int {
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
		if isTestingValue(stack, receiver.Name, alias) && (!isGuarded(stack) || hasIssueReference(call, info)) {
			lines = append(lines, fset.Position(call.Pos()).Line)
		}
		return true
	})
	return lines
}

func hasIssueReference(call *ast.CallExpr, info *types.Info) bool {
	for _, arg := range call.Args {
		if text, ok := resolveStringConstant(arg, info); ok && issueReference.MatchString(text) {
			return true
		}
	}
	return false
}

func resolveStringConstant(expr ast.Expr, info *types.Info) (string, bool) {
	if info != nil {
		if tv, ok := info.Types[expr]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
			return constant.StringVal(tv.Value), true
		}
	}
	if lit, ok := expr.(*ast.BasicLit); ok && lit.Kind == token.STRING {
		if text, err := strconv.Unquote(lit.Value); err == nil {
			return text, true
		}
		return lit.Value, true
	}
	return "", false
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

func getCanonicalPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		p = resolved
	}
	return filepath.Clean(p)
}

type typedFile struct {
	file *ast.File
	fset *token.FileSet
	info *types.Info
}

func indexTypedTestFiles(pkgs []*packages.Package) map[string]typedFile {
	index := make(map[string]typedFile)
	for _, pkg := range pkgs {
		if pkg == nil || pkg.TypesInfo == nil || pkg.Fset == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			filename := pkg.Fset.Position(file.Pos()).Filename
			if !strings.HasSuffix(filename, "_test.go") {
				continue
			}
			key := getCanonicalPath(filename)
			if _, exists := index[key]; !exists {
				index[key] = typedFile{file: file, fset: pkg.Fset, info: pkg.TypesInfo}
			}
		}
	}
	return index
}

// scan is what a walk over the test files of the trees found: the rejected skips, total files read, and type-checked files read.
type scan struct {
	found      []string
	files      int
	typedFiles int
}

func listBareTestSkips(root string, trees []string, pkgs []*packages.Package) (scan, error) {
	var out scan
	typed := indexTypedTestFiles(pkgs)
	fsys := os.DirFS(root)
	for _, tree := range trees {
		if err := walkTreeTestSkips(fsys, root, tree, typed, &out); err != nil {
			return scan{}, err
		}
	}
	return out, nil
}

func walkTreeTestSkips(fsys fs.FS, root, tree string, typed map[string]typedFile, out *scan) error {
	return fs.WalkDir(fsys, tree, func(rel string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return decideDirStep(fsys, tree, rel, entry.Name())
		}
		if !strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		lines, isTyped, scanErr := scanTestFile(filepath.Join(root, filepath.FromSlash(rel)), typed)
		if scanErr != nil {
			return scanErr
		}
		if isTyped {
			out.typedFiles++
		}
		out.files++
		for _, line := range lines {
			out.found = append(out.found, rel+":"+strconv.Itoa(line)+" skips a test outside an if or a switch, or names an issue: a skip waits on the machine, or the test is deleted")
		}
		return nil
	})
}

func decideDirStep(fsys fs.FS, tree, rel, name string) error {
	if rel == tree {
		return nil
	}
	if _, statErr := fs.Stat(fsys, path.Join(rel, "go.mod")); isSkippedDir(name) || statErr == nil {
		return fs.SkipDir
	}
	return nil
}

func scanTestFile(abs string, typed map[string]typedFile) ([]int, bool, error) {
	if tf, ok := typed[getCanonicalPath(abs)]; ok {
		return listBareSkips(tf.file, tf.fset, tf.info), true, nil
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, abs, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, false, err
	}
	return listBareSkips(file, fset, nil), false, nil
}

// Check fails on a Skip, Skipf or SkipNow of a Go test that no if or switch guards, or whose constant message names an issue.
func Check(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	root, err := filepath.Abs(load.RepoRootDir)
	if err != nil {
		t.Fatal(err)
	}
	trees, err := listModuleTrees(root)
	if err != nil {
		t.Fatal(err)
	}
	var pkgs []*packages.Package
	for _, dir := range load.ListWorkspaceModules(t) {
		pkgs = append(pkgs, workspace.ListModule(t, dir)...)
	}
	got, err := listBareTestSkips(root, trees, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range got.found {
		t.Error(one)
	}
	if len(trees) == 0 || got.files == 0 || got.typedFiles == 0 {
		t.Fatalf("%d test files (%d type-checked) of %d modules read: the rule is checked against nothing", got.files, got.typedFiles, len(trees))
	}
}
