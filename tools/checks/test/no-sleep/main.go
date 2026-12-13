// Command no-sleep reports the timed waits of Go tests: a call of time.Sleep and a statement that only receives from
// time.After, outside a function literal given to synctest.Test or synctest.Run of testing/synctest, where time is the
// fake clock of the bubble. A receive from time.After in a case of a select is the failure timeout of a wait and is
// not reported. It reads the paths of the files to check from standard input, one per line. Each file is parsed with
// go/parser and checked alone with go/types, its imports standing as empty packages, so a selector counts when its
// left side is the package itself, under any name the file gives it, and not a variable that covers that name.
package main

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"slices"
	"strings"
)

// Finding is one timed wait of a test file.
type Finding struct {
	Path string
	Line int
}

const message = "a timed wait synchronizes the test: wait on a signal or move a fake clock"

func main() {
	var findings []Finding
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		path := strings.TrimSpace(scanner.Text())
		if !strings.HasSuffix(path, "_test.go") {
			continue
		}
		src, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", path, err)
			os.Exit(2)
		}
		found, err := Check(path, src)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", path, err)
			os.Exit(2)
		}
		findings = append(findings, found...)
	}
	var report strings.Builder
	for _, one := range findings {
		fmt.Fprintf(&report, "%s:%d: %s\n", one.Path, one.Line, message)
	}
	if _, err := os.Stdout.WriteString(report.String()); err != nil {
		os.Exit(2)
	}
	if len(findings) > 0 {
		os.Exit(1)
	}
}

// emptyImports gives each imported path an empty package, so the file type-checks alone.
type emptyImports struct{}

func (emptyImports) Import(path string) (*types.Package, error) {
	pkg := types.NewPackage(path, path[strings.LastIndex(path, "/")+1:])
	pkg.MarkComplete()
	return pkg, nil
}

// Check returns the timed waits of one Go test source, or the error of a source that does not parse.
func Check(path string, src []byte) ([]Finding, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		return nil, err
	}
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}}
	typeErrors := 0
	config := types.Config{Importer: emptyImports{}, Error: func(error) { typeErrors++ }}
	if _, err := config.Check(file.Name.Name, fset, []*ast.File{file}, info); err != nil && typeErrors == 0 {
		return nil, err
	}
	walk := &sleepWalk{fset: fset, path: path, uses: info.Uses}
	walk.visit(file, nil, false)
	return walk.findings, nil
}

type sleepWalk struct {
	fset     *token.FileSet
	path     string
	uses     map[*ast.Ident]types.Object
	findings []Finding
}

func (w *sleepWalk) isPackageCall(expr ast.Expr, path string, functions ...string) bool {
	call, isCall := ast.Unparen(expr).(*ast.CallExpr)
	if !isCall {
		return false
	}
	selector, isSelector := call.Fun.(*ast.SelectorExpr)
	if !isSelector {
		return false
	}
	ident, isIdent := selector.X.(*ast.Ident)
	if !isIdent {
		return false
	}
	pkg, isPackage := w.uses[ident].(*types.PkgName)
	if !isPackage || pkg.Imported().Path() != path {
		return false
	}
	return slices.Contains(functions, selector.Sel.Name)
}

func (w *sleepWalk) report(node ast.Node) {
	w.findings = append(w.findings, Finding{Path: w.path, Line: w.fset.Position(node.Pos()).Line})
}

func (w *sleepWalk) visit(node, parent ast.Node, isInBubble bool) {
	if !isInBubble {
		w.check(node, parent)
	}
	if call, isCall := node.(*ast.CallExpr); isCall && w.isPackageCall(call, "testing/synctest", "Test", "Run") {
		w.visit(call.Fun, call, isInBubble)
		for _, argument := range call.Args {
			_, isLiteral := argument.(*ast.FuncLit)
			w.visit(argument, call, isInBubble || isLiteral)
		}
		return
	}
	ast.Inspect(node, func(child ast.Node) bool {
		if child == node {
			return true
		}
		if child != nil {
			w.visit(child, node, isInBubble)
		}
		return false
	})
}

func (w *sleepWalk) check(node, parent ast.Node) {
	if call, isCall := node.(*ast.CallExpr); isCall && w.isPackageCall(call, "time", "Sleep") {
		w.report(call)
		return
	}
	statement, isStatement := node.(*ast.ExprStmt)
	if !isStatement {
		return
	}
	if clause, isClause := parent.(*ast.CommClause); isClause && clause.Comm == statement {
		return
	}
	receive, isReceive := ast.Unparen(statement.X).(*ast.UnaryExpr)
	if isReceive && receive.Op == token.ARROW && w.isPackageCall(receive.X, "time", "After") {
		w.report(statement)
	}
}
