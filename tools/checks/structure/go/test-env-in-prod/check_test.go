// Package testenvinprod is the check `go/test-env-in-prod`, run on the tree with the planted violations that prove it.
package testenvinprod

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

// TestNoReleaseFileNamesATestVariable checks that no file a release binary compiles holds a name that starts
// with NUMEN_TEST_: a test switch reachable there lets an environment variable replace a real engine.
func TestNoReleaseFileNamesATestVariable(t *testing.T) {
	root, err := filepath.Abs(load.RepoRootDir)
	if err != nil {
		t.Fatal(err)
	}
	trees, err := listProductionTrees(root)
	if err != nil {
		t.Fatal(err)
	}
	found, files, err := getTestEnvLiterals(root, trees)
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range found {
		t.Error(one)
	}
	if len(trees) == 0 || files == 0 {
		t.Fatalf("%d files of %d modules read: the rule is checked against nothing", files, len(trees))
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

// The rule rejects the name in a file that a release build compiles, whatever else the file holds, and
// accepts it in a test file and in a file only a debug build compiles.
func TestTestEnvRule_RejectsTheNameOnlyInAFileAReleaseBuildCompiles(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"libs/m/go.mod":         "module m\n",
		"libs/m/plain.go":       "package m\n\nconst Name = \"NUMEN_TEST_MOCK_ML\"\n",
		"libs/m/raw.go":         "package m\n\nconst Raw = `NUMEN_TEST_RAW`\n",
		"libs/m/negated.go":     "//go:build !numen_debug\n\npackage m\n\nconst Off = \"NUMEN_TEST_OFF\"\n",
		"libs/m/other.go":       "//go:build linux\n\npackage m\n\nconst Linux = \"NUMEN_TEST_LINUX\"\n",
		"libs/m/mixed.go":       "//go:build linux && !windows\n\npackage m\n\nconst Mixed = \"NUMEN_TEST_MIXED\"\n",
		"libs/m/either.go":      "//go:build numen_debug || linux\n\npackage m\n\nconst Either = \"NUMEN_TEST_EITHER\"\n",
		"libs/m/debug.go":       "//go:build numen_debug\n\npackage m\n\nconst Name = \"NUMEN_TEST_DEBUG\"\n",
		"libs/m/debug_linux.go": "//go:build numen_debug && linux\n\npackage m\n\nconst Linux = \"NUMEN_TEST_DEBUG_LINUX\"\n",
		"libs/m/unrelated.go":   "package m\n\nconst Unrelated = \"NUMEN_PLUGIN_ID\"\n\nvar _ = \"x NUMEN_TEST_\"\n",
		"libs/m/plain_test.go":  "package m\n\nconst InTest = \"NUMEN_TEST_IN_TEST\"\n",
		"libs/m/testdata/t.go":  "package m\n\nconst Data = \"NUMEN_TEST_DATA\"\n",
		"libs/m/nested/go.mod":  "module n\n",
		"libs/m/nested/n.go":    "package n\n\nconst Nested = \"NUMEN_TEST_NESTED\"\n",
		"tools/t/go.mod":        "module t\n",
		"tools/t/t.go":          "package t\n\nconst Tool = \"NUMEN_TEST_TOOL\"\n",
		"go.work":               "go 1.26\n\nuse (\n\t./libs/m\n\t./tools/t\n)\n",
	})
	trees, err := listProductionTrees(dir)
	if err != nil {
		t.Fatal(err)
	}

	found, files, err := getTestEnvLiterals(dir, trees)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"libs/m/either.go:5 holds the name NUMEN_TEST_EITHER in a file without the numen_debug build tag",
		"libs/m/mixed.go:5 holds the name NUMEN_TEST_MIXED in a file without the numen_debug build tag",
		"libs/m/negated.go:5 holds the name NUMEN_TEST_OFF in a file without the numen_debug build tag",
		"libs/m/other.go:5 holds the name NUMEN_TEST_LINUX in a file without the numen_debug build tag",
		"libs/m/plain.go:3 holds the name NUMEN_TEST_MOCK_ML in a file without the numen_debug build tag",
		"libs/m/raw.go:3 holds the name NUMEN_TEST_RAW in a file without the numen_debug build tag",
	}
	if !slices.Equal(found, want) {
		t.Errorf("the rule rejects\n%v\nwant\n%v", found, want)
	}
	if files != 9 {
		t.Errorf("%d files read, want 9: the test files, testdata, nested modules and tools are not read", files)
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}
