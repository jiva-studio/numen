// Package hosttestimporters is the check `go/hosttest-importers`, run on the tree with the planted violations that prove it.
//
// testdata/importers.json names the folders whose Go files import the fake host. Lines are only deleted from it.
package hosttestimporters

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

func TestOnlyListedPackagesImportTheFakeHost(t *testing.T) {
	root, err := filepath.Abs(load.RepoRootDir)
	if err != nil {
		t.Fatal(err)
	}
	importers, err := findImporters(root, load.ListWorkspaceModules(t))
	if err != nil {
		t.Fatal(err)
	}
	allowed, err := readAllowedImporters()
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range listProblems(importers, allowed) {
		t.Error(one)
	}
}

func TestImporterRule_FindsEveryFormOfTheImport(t *testing.T) {
	const fakeHost = load.NumenRoot + fakeHostDir
	root := load.WriteTreeFixture(t, map[string]string{
		fakeHostDir + "/hosttest.go":         "package hosttest\n\nimport \"testing\"\n\nvar _ testing.TB\n",
		fakeHostDir + "/hosttest_test.go":    "package hosttest_test\n\nimport \"" + fakeHost + "\"\n",
		"plugins/plain/plain_test.go":        "package plain\n\nimport \"" + fakeHost + "\"\n",
		"plugins/plain/second_test.go":       "package plain\n\nimport \"" + fakeHost + "\"\n",
		"plugins/external/external_test.go":  "package external_test\n\nimport \"" + fakeHost + "\"\n",
		"plugins/aliased/aliased_test.go":    "package aliased\n\nimport fake \"" + fakeHost + "\"\n",
		"plugins/below/below_test.go":        "package below\n\nimport \"" + fakeHost + "/windowtest\"\n",
		"plugins/helper/helpertest/world.go": "package helpertest\n\nimport \"" + fakeHost + "\"\n",
		"plugins/platform/platform_test.go":  "//go:build plan9\n\npackage platform\n\nimport \"" + fakeHost + "\"\n",
		"plugins/other/other_test.go":        "package other\n\nimport \"" + fakeHost + "extra\"\n",
		"plugins/text/text_test.go":          "package text\n\nimport \"testing\"\n\n// " + fakeHost + "\nvar _ testing.TB\n\nconst name = \"" + fakeHost + "\"\n",
	})

	got, err := findImporters(root, []string{root})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"plugins/aliased",
		"plugins/below",
		"plugins/external",
		"plugins/helper/helpertest",
		"plugins/plain",
		"plugins/platform",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the rule finds %v, want %v", got, want)
	}
}

func TestImporterRule_FailsWithoutTheFakeHost(t *testing.T) {
	root := load.WriteTreeFixture(t, map[string]string{
		"plugins/plain/plain_test.go": "package plain\n\nimport \"testing\"\n\nvar _ testing.TB\n",
	})
	if _, err := findImporters(root, []string{root}); err == nil {
		t.Error("a tree without the fake host passed")
	}
}

func TestImporterList_RejectsNewAndRemovedImporters(t *testing.T) {
	got := listProblems([]string{"plugins/kept", "plugins/new"}, []string{"plugins/kept", "plugins/removed"})
	if len(got) != 2 {
		t.Fatalf("the list rejects %v, want one new and one removed importer", got)
	}
	if !strings.HasPrefix(got[0], "plugins/new imports the fake host") {
		t.Errorf("the first problem is %q, want the import of plugins/new", got[0])
	}
	if !strings.HasPrefix(got[1], "plugins/removed does not import the fake host") {
		t.Errorf("the second problem is %q, want the line of plugins/removed", got[1])
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}
