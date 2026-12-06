// Package ownersentinel is the check `go/owner-sentinel`, run on the tree with the planted violations that prove it.
package ownersentinel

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

func listSettingsFolders() []string {
	return []string{
		filepath.Join("libs", "core", "kernel", "domain", "settings"),
		filepath.Join("libs", "core", "kernel", "adapter", "settings"),
	}
}

// No non-test Go file outside the settings code compares a value with the owner of the shell: a branch on
// the owner key spreads to every place that needs the app part of the settings.
func TestNoGoFileComparesWithTheAppOwnerOutsideTheSettingsCode(t *testing.T) {
	found, err := findOwnerComparisons(load.RepoRootDir, []string{"libs", "apps", "plugins", "tools"})
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range found {
		t.Error(one)
	}
}

// TestOwnerWalk_FindsThePlantedComparisons verifies that the walk finds a comparison in a use case, a plugin
// and a tool, and passes the two settings folders, a test file and a folder of test data.
func TestOwnerWalk_FindsThePlantedComparisons(t *testing.T) {
	root := load.WriteTreeFixture(t, map[string]string{
		"libs/core/kernel/usecase/connection/refresh.go":      "package connection\n\nimport settings \"x/domain/settings\"\n\nfunc isApp(id string) bool { return id == settings.AppOwner }\n",
		"plugins/notes/backend/service/owner.go":              "package service\n\nfunc isApp(id string) bool { return id != \"app\" }\n",
		"tools/checks/load/owner.go":                          "package load\n\nfunc isApp(id string) bool {\n\tswitch id {\n\tcase \"app\":\n\t\treturn true\n\t}\n\treturn false\n}\n",
		"libs/core/kernel/domain/settings/values.go":          "package settings\n\nconst AppOwner = \"app\"\n\nfunc IsAppOwner(owner string) bool { return owner == AppOwner }\n",
		"libs/core/kernel/adapter/settings/owner.go":          "package settings\n\nfunc f(owner string) bool { return owner == \"app\" }\n",
		"libs/core/kernel/usecase/connection/refresh_test.go": "package connection\n\nfunc f(id string) bool { return id == \"app\" }\n",
		"libs/core/kernel/usecase/testdata/x.go":              "package x\n\nfunc f(id string) bool { return id == \"app\" }\n",
		"libs/core/kernel/usecase/rerank.go":                  "package usecase\n\nimport settings \"x/domain/settings\"\n\nfunc f(call func(string)) { call(settings.AppOwner) }\n",
	})
	found, err := findOwnerComparisons(root, []string{"libs", "apps", "plugins", "tools"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"libs/core/kernel/usecase/connection/refresh.go:5",
		"plugins/notes/backend/service/owner.go:3",
		"tools/checks/load/owner.go:5",
	}
	var got []string
	for _, one := range found {
		parts := strings.SplitN(one, ":", 3)
		got = append(got, parts[0]+":"+parts[1])
	}
	if !slices.Equal(got, want) {
		t.Errorf("the walk found %v, want %v", got, want)
	}
}

// TestOwnerWalk_FailsOnAnEmptyTree verifies that a root without a Go file is an error, not a pass.
func TestOwnerWalk_FailsOnAnEmptyTree(t *testing.T) {
	if _, err := findOwnerComparisons(t.TempDir(), []string{"libs"}); err == nil {
		t.Error("a walk over a tree without a Go file passed")
	}
}

// The rule refuses ==, != and a case against the constant AppOwner, named or qualified, or the text "app",
// and a switch over either, and lets through a call that hands the owner on, a declaration and other texts.
func TestOwnerRule_RejectsComparisonsWithTheAppOwner(t *testing.T) {
	const source = `package p

import s "x/settings"

func f(owner string) {
	_ = owner == s.AppOwner
	_ = AppOwner != owner
	_ = owner == "app"
	_ = (owner) == ("app")
	switch owner {
	case "x", s.AppOwner:
	}
	switch "app" {
	case owner:
	}
	switch s.AppOwner {
	case owner:
	}
	g(s.AppOwner)
	_ = owner == "apps"
	_ = owner == s.OtherOwner
	_ = owner + "app"
	h := s.AppOwner
	_ = h
}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := getOwnerComparisons(fset, file)
	want := []int{6, 7, 8, 9, 11, 13, 16}
	if !slices.Equal(got, want) {
		t.Errorf("the rule refuses the lines %v, want %v", got, want)
	}
}

func isSkippedFolder(name string) bool {
	return name == "node_modules" || name == "testdata" || (strings.HasPrefix(name, ".") && name != ".")
}

func findOwnerComparisons(root string, folders []string) ([]string, error) {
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
				if isSkippedFolder(entry.Name()) || slices.Contains(listSettingsFolders(), rel) {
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
			for _, line := range getOwnerComparisons(fset, file) {
				found = append(found, fmt.Sprintf("%s:%d: a value is compared with the owner of the shell; use settings.IsAppOwner or settings.IsAppPath", filepath.ToSlash(rel), line))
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
