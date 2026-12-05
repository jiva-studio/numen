// Package pathescape is the check `go/path-escape`, run on the tree with the planted violations that prove it.
package pathescape

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

// helperFolder is the one place that decides whether a path escapes its root.
var helperFolder = filepath.Join("libs", "shared", "pathscope")

// No non-test Go file outside the helper compares a path with "..", or hands it to strings.HasPrefix or
// strings.HasSuffix: a rule written many times is corrected in some copies only, and one wrong copy of it
// is a vulnerability.
func TestNoGoFileTestsForAPathEscapeByHand(t *testing.T) {
	found, err := findPathEscapeTests(load.RepoRootDir, []string{"libs", "apps", "plugins", "tools"})
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range found {
		t.Error(one)
	}
}

// TestPathEscapeWalk_FindsThePlantedTests verifies that the walk finds a comparison and a prefix test
// in a file of the core, a plugin and a tool, and passes the helper, a test file and a folder of test data.
func TestPathEscapeWalk_FindsThePlantedTests(t *testing.T) {
	root := load.WriteTreeFixture(t, map[string]string{
		"libs/core/kernel/vault.go":      "package vault\n\nfunc escapes(rel string) bool { return rel == \"..\" }\n",
		"plugins/notes/note.go":          "package note\n\nimport \"strings\"\n\nfunc escapes(p string) bool { return strings.HasPrefix(p, \"../\") }\n",
		"tools/checks/load/dir.go":       "package load\n\nimport (\n\t\"path/filepath\"\n\t\"strings\"\n)\n\nfunc escapes(p string) bool { return strings.HasPrefix(p, \"..\"+string(filepath.Separator)) }\n",
		"libs/shared/pathscope/path.go":  "package pathscope\n\nfunc escapes(rel string) bool { return rel == \"..\" }\n",
		"libs/core/kernel/vault_test.go": "package vault\n\nfunc escapes(rel string) bool { return rel == \"..\" }\n",
		"libs/core/kernel/testdata/x.go": "package x\n\nfunc escapes(rel string) bool { return rel == \"..\" }\n",
		"apps/desktop/clean.go":          "package desktop\n\nimport \"path/filepath\"\n\nfunc join() string { return filepath.Join(\"..\", \"x\") }\n",
	})
	found, err := findPathEscapeTests(root, []string{"libs", "apps", "plugins", "tools"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"libs/core/kernel/vault.go:3",
		"plugins/notes/note.go:5",
		"tools/checks/load/dir.go:8",
	}
	var got []string
	for _, one := range found {
		got = append(got, strings.SplitN(one, ":", 3)[0]+":"+strings.SplitN(one, ":", 3)[1])
	}
	if !slices.Equal(got, want) {
		t.Errorf("the walk found %v, want %v", got, want)
	}
}

// TestPathEscapeWalk_FailsOnAnEmptyTree verifies that a root without a Go file is an error, not a pass.
func TestPathEscapeWalk_FailsOnAnEmptyTree(t *testing.T) {
	if _, err := findPathEscapeTests(t.TempDir(), []string{"libs"}); err == nil {
		t.Error("a walk over a tree without a Go file passed")
	}
}

// The rule refuses a comparison with "..", and a prefix or suffix test that takes "..", "../" or
// ".."+string(filepath.Separator), and lets through the calls and names that only hold the text.
func TestPathEscapeRule_RejectsHandWrittenTests(t *testing.T) {
	const source = `package p

import (
	"path/filepath"
	"strings"
)

func f(rel, name string) {
	_ = rel == ".."
	_ = ".." != rel
	_ = strings.HasPrefix(rel, "..")
	_ = strings.HasPrefix(rel, "../")
	_ = strings.HasPrefix(rel, ".."+string(filepath.Separator))
	_ = strings.HasSuffix(rel, "..")
	_ = (rel == (".."))
	_ = filepath.Join(rel, "..")
	_ = strings.HasPrefix(rel, "x")
	_ = strings.Contains(rel, "..")
	_ = rel == "..x"
	_ = rel == name
	_ = name + ".."
}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := getPathEscapeTests(fset, file)
	want := []int{9, 10, 11, 12, 13, 14, 15}
	if !slices.Equal(got, want) {
		t.Errorf("the rule refuses the lines %v, want %v", got, want)
	}
}

func isSkippedFolder(name string) bool {
	return name == "node_modules" || name == "testdata" || (strings.HasPrefix(name, ".") && name != ".")
}

func findPathEscapeTests(root string, folders []string) ([]string, error) {
	// Fails when it reads no file.
	var found []string
	var read int
	for _, folder := range folders {
		err := filepath.WalkDir(filepath.Join(root, folder), func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				if os.IsNotExist(err) {
					return filepath.SkipDir
				}
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if isSkippedFolder(entry.Name()) || rel == helperFolder {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				return err
			}
			read++
			for _, line := range getPathEscapeTests(fset, file) {
				found = append(found, fmt.Sprintf("%s:%d: a path is tested for an escape by hand; use libs/shared/pathscope", filepath.ToSlash(rel), line))
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if read == 0 {
		return nil, fmt.Errorf("no Go file read under %s: the walk checks nothing", root)
	}
	slices.Sort(found)
	return found, nil
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}
