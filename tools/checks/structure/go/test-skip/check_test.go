package testskip

import (
	"errors"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func loadTreePackages(t *testing.T, dir string, trees []string) []*packages.Package {
	t.Helper()
	var pkgs []*packages.Package
	for _, tree := range trees {
		pkgs = append(pkgs, load.LoadPackages(t, filepath.Join(dir, filepath.FromSlash(tree)), []string{"GOWORK=off"}, "./...")...)
	}
	return pkgs
}

// The rule rejects a skip with no condition around it, whatever the method, the receiver name or the scope, and
// accepts a skip under an if or a switch, a call of another type and a file that is not a test.
func TestSkipRule_RejectsOnlyTheSkipsNoConditionGuards(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"go.work":  "go 1.26\n\nuse (\n\t./m\n)\n",
		"m/go.mod": "module m\n\ngo 1.26\n",
		"m/bare_test.go": `package m

import "testing"

func TestBare(t *testing.T) {
	t.Skip("later")
}

func TestBareFormat(t *testing.T) {
	t.Skipf("later %d", 1)
}

func TestBareNow(t *testing.T) {
	t.SkipNow()
}

func TestRenamed(tb testing.TB) {
	tb.Skip("later")
}

func TestBenchmark(b *testing.B) {
	b.Skip("later")
}

func TestClosure(t *testing.T) {
	t.Run("one", func(inner *testing.T) {
		inner.Skip("later")
	})
}

func skipAlways(t *testing.T) {
	t.Skip("always")
}
`,
		"m/guarded_test.go": `package m

import (
	"runtime"
	"testing"
)

const okReason = "no symbolic links"

func TestIf(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no symbolic links")
	}
}

func TestIfConst(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip(okReason)
	}
}

func TestSwitch(t *testing.T) {
	switch runtime.GOOS {
	case "plan9":
		t.Skip("no")
	}
}

func skipOnWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("no")
	}
}

func TestIfWithClosure(t *testing.T) {
	if testing.Short() {
		t.Run("one", func(inner *testing.T) { inner.Skip("short") })
	}
}
`,
		"m/issue_test.go": `package m

import (
	"runtime"
	"testing"
)

const (
	issueReason = "waits for #123"
	issuePrefix = "waits for "
	issueNumber = "#456"
)

type skipReason string

const typedIssueReason skipReason = "waits for #789"

func TestIssue(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("waits for #123")
	}
}

func TestIssueConst(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip(issueReason)
	}
}

func TestIssueFormatConst(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skipf(issueReason)
	}
}

func TestIssueFormatArgConst(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skipf("blocked on %s", issueNumber)
	}
}

func TestIssueConcatLiteral(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("waits for " + "#123")
	}
}

func TestIssueConcatConst(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip(issuePrefix + issueNumber)
	}
}

func TestIssueProdConst(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip(prodIssueReason)
	}
}

func TestIssueTypedConst(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip(typedIssueReason)
	}
}
`,
		"m/other_os_test.go": `//go:build plan9

package m

import (
	"runtime"
	"testing"
)

func TestPlan9Bare(t *testing.T) {
	t.Skip("later")
}

func TestPlan9Issue(t *testing.T) {
	if runtime.GOOS == "plan9" {
		t.Skip("waits for #999")
	}
}

func TestPlan9Guarded(t *testing.T) {
	if runtime.GOOS == "plan9" {
		t.Skip("no symbolic links")
	}
}
`,
		"m/aliased_test.go": `package m

import test "testing"

func TestAliased(t *test.T) {
	t.Skip("later")
}
`,
		"m/other_test.go": `package m

import "testing"

type runner struct{}

func (runner) Skip(string) {}

func TestOtherType(t *testing.T) {
	var r runner
	r.Skip("not a test")
}
`,
		"m/prod.go":                      "package m\n\nconst prodIssueReason = \"waits for #321\"\n\nfunc Skip(t interface{ Skip(...any) }) { t.Skip(\"x\") }\n",
		"m/sub/guarded_test.go":          "package sub\n",
		"m/testdata/data_test.go":        "package m\n\nimport \"testing\"\n\nfunc TestData(t *testing.T) { t.Skip(\"x\") }\n",
		"m/.cache/invalid_test.go":       "invalid",
		"m/node_modules/invalid_test.go": "invalid",
		"m/nested/go.mod":                "module nested\n",
		"m/nested/invalid_test.go":       "invalid",
	})
	trees, err := listModuleTrees(dir)
	if err != nil {
		t.Fatal(err)
	}

	got, err := listBareTestSkips(dir, trees, loadTreePackages(t, dir, trees))
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"m/aliased_test.go:6",
		"m/bare_test.go:6",
		"m/bare_test.go:10",
		"m/bare_test.go:14",
		"m/bare_test.go:18",
		"m/bare_test.go:22",
		"m/bare_test.go:27",
		"m/bare_test.go:32",
		"m/issue_test.go:20",
		"m/issue_test.go:26",
		"m/issue_test.go:32",
		"m/issue_test.go:38",
		"m/issue_test.go:44",
		"m/issue_test.go:50",
		"m/issue_test.go:56",
		"m/issue_test.go:62",
		"m/other_os_test.go:11",
		"m/other_os_test.go:16",
	}
	if len(got.found) != len(want) {
		t.Fatalf("the rule rejects\n%v\nwant the lines %v", got.found, want)
	}
	for i, line := range want {
		if !strings.HasPrefix(got.found[i], line+" ") {
			t.Errorf("rejection %d is %q, want it to start with %q", i, got.found[i], line)
		}
	}
	if got.files != 7 {
		t.Errorf("%d test files read, want 7 including the subpackage", got.files)
	}
	if got.typedFiles != 6 {
		t.Errorf("%d test files type-checked, want 6: plan9 file falls back to AST", got.typedFiles)
	}
}

func TestSkipRule_TracksOnlyTheCurrentScope(t *testing.T) {
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, "scope_test.go", `package scope
import (
	"other"
	test "testing"
)
func check(x int, m *test.M, r *other.T, t *test.T, b *test.B, f *test.F, tb test.TB) {
	switch any(x).(type) { case int: t.Skip("guarded") }
	f.Skip("unconditional")
	r.Skip("other package")
	m.Skip("other type")
	x.Skip("other receiver")
	t.Log("ordinary call")
	t.Helper()
	b.SkipNow()
	tb.Skipf("unconditional")
	func(inner *test.T) { inner.Skip("unconditional") }(t)
	inner.Skip("outside the closure")
	other.T{}.Skip("other receiver")
	other.T{}.Skip(func(inner *test.T) { inner.Skip("nested") })
}
`, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := listBareSkips(file, set, nil), []int{8, 14, 15, 16, 19}; !slices.Equal(got, want) {
		t.Errorf("rejected lines = %v, want %v", got, want)
	}
}

func TestSkipRule_ReportsUntypedFallback(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"sample_test.go": "package sample\nimport \"testing\"\nfunc TestSample(t *testing.T) { t.Skip(\"pending\") }\n",
	})
	lines, isTyped, err := scanTestFile(filepath.Join(dir, "sample_test.go"), nil)
	if err != nil || isTyped || !slices.Equal(lines, []int{3}) {
		t.Fatalf("scan = %v, typed = %v, error = %v, want untyped skip on line 3", lines, isTyped, err)
	}
}

func TestSkipRule_RequiresAnIdentifierForTheTestingPackage(t *testing.T) {
	expr, err := parser.ParseExpr("(testing).T")
	if err != nil {
		t.Fatal(err)
	}
	if isTestingType(expr, "testing") {
		t.Error("a parenthesized selector receiver was accepted as a package identifier")
	}
}

func TestSkipRule_RecognizesOnlyUsableTestingImports(t *testing.T) {
	for source, want := range map[string]string{
		`import "other"`:        "",
		`import . "testing"`:    "",
		`import _ "testing"`:    "",
		`import "testing"`:      "testing",
		`import test "testing"`: "test",
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "imports.go", "package p\n"+source, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		if got := getTestingAlias(file); got != want {
			t.Errorf("%s gives %q, want %q", source, got, want)
		}
	}
}

func TestSkipRule_ResolvesOnlyStringConstants(t *testing.T) {
	for _, one := range []struct {
		expr     ast.Expr
		value    constant.Value
		want     string
		isString bool
	}{
		{ast.NewIdent("reason"), constant.MakeString("issue #123"), "issue #123", true},
		{ast.NewIdent("number"), constant.MakeInt64(123), "", false},
		{ast.NewIdent("variable"), nil, "", false},
		{&ast.BasicLit{Kind: token.INT, Value: "42"}, nil, "", false},
		{&ast.BasicLit{Kind: token.STRING, Value: `"issue \x23123"`}, nil, "issue #123", true},
		{&ast.BasicLit{Kind: token.STRING, Value: "unquoted"}, nil, "unquoted", true},
	} {
		info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
		if _, isIdent := one.expr.(*ast.Ident); isIdent {
			info.Types[one.expr] = types.TypeAndValue{Value: one.value}
		}
		got, ok := resolveStringConstant(one.expr, info)
		if got != one.want || ok != one.isString {
			t.Errorf("constant %v = %q, %v, want %q, %v", one.expr, got, ok, one.want, one.isString)
		}
	}
}

func TestModuleTrees_ReportsMissingAndInvalidWorkspaces(t *testing.T) {
	if _, err := listModuleTrees(t.TempDir()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing workspace = %v, want os.ErrNotExist", err)
	}
	invalid := writeTree(t, map[string]string{"go.work": "invalid"})
	if _, err := listModuleTrees(invalid); err == nil {
		t.Error("invalid workspace was accepted")
	}
	dir := writeTree(t, map[string]string{"go.work": "go 1.26\nuse (\n\t./z\n\t./a\n)\n"})
	if got, err := listModuleTrees(dir); err != nil || !slices.Equal(got, []string{"a", "z"}) {
		t.Errorf("module trees = %v, %v, want a and z in order", got, err)
	}
}

func TestSkipRule_ReportsMissingTreesAndInvalidTestFiles(t *testing.T) {
	root := writeTree(t, map[string]string{"m/broken_test.go": "invalid"})
	if _, err := listBareTestSkips(root, []string{"missing"}, nil); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing module = %v, want os.ErrNotExist", err)
	}
	if _, err := listBareTestSkips(root, []string{"m"}, nil); err == nil || !strings.Contains(err.Error(), "broken_test.go") {
		t.Errorf("invalid test = %v, want an error naming broken_test.go", err)
	}
	lines, isTyped, err := scanTestFile(filepath.Join(root, "m", "broken_test.go"), nil)
	if err == nil || isTyped || lines != nil {
		t.Errorf("invalid test = %v, typed = %v, error = %v, want an untyped parse error with no lines", lines, isTyped, err)
	}
}

func TestSkipRule_IndexesOnlyTypedTestsByCanonicalPath(t *testing.T) {
	dir := writeTree(t, map[string]string{"m/test_test.go": "package m\n", "m/prod.go": "package m\n"})
	t.Chdir(dir)
	if err := os.Symlink("m", "alias"); err != nil {
		t.Fatal(err)
	}
	set := token.NewFileSet()
	var files []*ast.File
	for _, name := range []string{"alias/test_test.go", "m/prod.go"} {
		file, err := parser.ParseFile(set, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	info := new(types.Info)
	typed := &packages.Package{Syntax: files, Fset: set, TypesInfo: info}
	index := indexTypedTestFiles([]*packages.Package{
		nil, {Syntax: files, Fset: set}, {Syntax: files, TypesInfo: info}, typed,
	})
	key, err := filepath.EvalSymlinks(filepath.Join(dir, "m", "test_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	if got := index[key]; len(index) != 1 || got.file != files[0] || got.info != info || got.fset != set {
		t.Errorf("index = %v, want only the typed test at %s", index, key)
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}
