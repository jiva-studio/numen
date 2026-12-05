// Package testskip is the check `go/test-skip`, run on the tree with the planted violations that prove it.
package testskip

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

// TestNoTestIsSkippedWithoutACondition checks that a Skip, Skipf or SkipNow of a Go test is inside an if or a
// switch: a skip with no condition hides a test that no longer runs while the suite stays green.
func TestNoTestIsSkippedWithoutACondition(t *testing.T) {
	root, err := filepath.Abs(load.RepoRootDir)
	if err != nil {
		t.Fatal(err)
	}
	trees, err := listModuleTrees(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := listBareTestSkips(root, trees)
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range got.found {
		t.Error(one)
	}
	if len(trees) == 0 || got.files == 0 {
		t.Fatalf("%d test files of %d modules read: the rule is checked against nothing", got.files, len(trees))
	}
}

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

// The rule rejects a skip with no condition around it, whatever the method, the receiver name or the scope, and
// accepts a skip under an if or a switch, a call of another type and a file that is not a test.
func TestSkipRule_RejectsOnlyTheSkipsNoConditionGuards(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"go.work":  "go 1.26\n\nuse (\n\t./m\n)\n",
		"m/go.mod": "module m\n",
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

func TestIf(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no symbolic links")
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

func TestIssue(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("waits for #123")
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
		"m/prod.go":               "package m\n\nfunc Skip(t interface{ Skip(...any) }) { t.Skip(\"x\") }\n",
		"m/testdata/data_test.go": "package m\n\nimport \"testing\"\n\nfunc TestData(t *testing.T) { t.Skip(\"x\") }\n",
	})
	trees, err := listModuleTrees(dir)
	if err != nil {
		t.Fatal(err)
	}

	got, err := listBareTestSkips(dir, trees)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"m/aliased_test.go:6", "m/bare_test.go:6", "m/bare_test.go:10", "m/bare_test.go:14", "m/bare_test.go:18", "m/bare_test.go:22", "m/bare_test.go:27", "m/bare_test.go:32", "m/issue_test.go:10",
	}
	if len(got.found) != len(want) {
		t.Fatalf("the rule rejects\n%v\nwant the lines %v", got.found, want)
	}
	for i, line := range want {
		if !strings.HasPrefix(got.found[i], line+" ") {
			t.Errorf("rejection %d is %q, want it to start with %q", i, got.found[i], line)
		}
	}
	if got.files != 5 {
		t.Errorf("%d test files read, want 5: testdata is not read", got.files)
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}
