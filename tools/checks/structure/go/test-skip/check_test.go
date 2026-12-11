package testskip

import (
	"os"
	"path/filepath"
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
		"m/prod.go":               "package m\n\nconst prodIssueReason = \"waits for #321\"\n\nfunc Skip(t interface{ Skip(...any) }) { t.Skip(\"x\") }\n",
		"m/testdata/data_test.go": "package m\n\nimport \"testing\"\n\nfunc TestData(t *testing.T) { t.Skip(\"x\") }\n",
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
	if got.files != 6 {
		t.Errorf("%d test files read, want 6: testdata is not read", got.files)
	}
	if got.typedFiles != 5 {
		t.Errorf("%d test files type-checked, want 5: plan9 file falls back to AST", got.typedFiles)
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}
