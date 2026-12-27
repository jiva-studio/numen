package hosttestimporters

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

const fakeHostDir = "libs/plugin/sdk-go/host/hosttest"

//go:embed testdata/importers.json
var importersFile []byte

func readAllowedImporters() ([]string, error) {
	var list struct {
		Importers []string `json:"importers"`
	}
	if err := json.Unmarshal(importersFile, &list); err != nil {
		return nil, fmt.Errorf("testdata/importers.json: %w", err)
	}
	return list.Importers, nil
}

func isFakeHostImport(path string) bool {
	return load.IsWithin(path, load.NumenRoot+fakeHostDir)
}

func findImporters(root string, modules []string) ([]string, error) {
	var found []string
	hasFakeHost := false
	for _, module := range modules {
		imports, err := load.GetImports(module)
		if err != nil {
			return nil, err
		}
		for file, paths := range imports {
			rel, err := filepath.Rel(root, filepath.Dir(file))
			if err != nil {
				return nil, err
			}
			dir := filepath.ToSlash(rel)
			if load.IsWithin(dir, fakeHostDir) {
				hasFakeHost = true
				continue
			}
			if slices.ContainsFunc(paths, isFakeHostImport) {
				found = append(found, dir)
			}
		}
	}
	if !hasFakeHost {
		return nil, fmt.Errorf("no Go file read under %s: delete this check when the fake host is deleted", fakeHostDir)
	}
	slices.Sort(found)
	return slices.Compact(found), nil
}

func getDifference(from, in []string) []string {
	var difference []string
	for _, one := range from {
		if !slices.Contains(in, one) {
			difference = append(difference, one)
		}
	}
	return difference
}

func listProblems(importers, allowed []string) []string {
	var problems []string
	for _, dir := range getDifference(importers, allowed) {
		problems = append(problems, dir+" imports the fake host "+fakeHostDir+": write a small stub of the port the code takes beside the test, or a case in tests/plugins on the real core")
	}
	for _, dir := range getDifference(allowed, importers) {
		problems = append(problems, dir+" does not import the fake host "+fakeHostDir+": delete its line from tools/checks/structure/go/hosttest-importers/testdata/importers.json")
	}
	return problems
}
