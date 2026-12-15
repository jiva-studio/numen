// Package lintconfig is the check `go/lint-config`.
package lintconfig

import (
	"go/scanner"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
	"gopkg.in/yaml.v3"
)

func listLintConfigs(root string) ([]string, error) {
	var found []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if name := entry.Name(); name == "node_modules" || name == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(entry.Name(), ".golangci") && strings.HasSuffix(entry.Name(), ".yml") {
			found = append(found, path)
		}
		return nil
	})
	slices.Sort(found)
	return found, err
}

func readExhaustructPatterns(path string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var config struct {
		Linters struct {
			Settings struct {
				ExhaustructV5 struct {
					EnforcePatterns []string `yaml:"enforce-patterns"`
					IgnorePatterns  []string `yaml:"ignore-patterns"`
				} `yaml:"exhaustruct_v5"`
			} `yaml:"settings"`
		} `yaml:"linters"`
	}
	if err := yaml.Unmarshal(raw, &config); err != nil {
		return nil, err
	}
	exhaustruct := config.Linters.Settings.ExhaustructV5
	return append(slices.Clone(exhaustruct.EnforcePatterns), exhaustruct.IgnorePatterns...), nil
}

func listStructNames(pkgs []*packages.Package) []string {
	var names []string
	for _, pkg := range load.ListProductionPackages(pkgs) {
		scope := pkg.Types.Scope()
		for _, name := range scope.Names() {
			object, ok := scope.Lookup(name).(*types.TypeName)
			if !ok || object.IsAlias() {
				continue
			}
			if _, ok := object.Type().Underlying().(*types.Struct); ok {
				names = append(names, pkg.PkgPath+"."+name)
			}
		}
	}
	return names
}

func getDeadPatterns(patterns, names []string) ([]string, error) {
	var dead []string
	for _, pattern := range patterns {
		expr, err := regexp.Compile(pattern)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(names, expr.MatchString) {
			dead = append(dead, pattern)
		}
	}
	return dead, nil
}

func Check(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	var names []string
	for _, pkgs := range workspace {
		names = append(names, listStructNames(pkgs)...)
	}
	root, err := filepath.Abs(load.RepoRootDir)
	if err != nil {
		t.Fatal(err)
	}
	configs, err := listLintConfigs(root)
	if err != nil {
		t.Fatal(err)
	}
	patterns := 0
	for _, config := range configs {
		list, err := readExhaustructPatterns(config)
		if err != nil {
			t.Fatal(err)
		}
		patterns += len(list)
		dead, err := getDeadPatterns(list, names)
		if err != nil {
			t.Fatalf("%s: %v", config, err)
		}
		for _, one := range dead {
			t.Errorf("%s: the exhaustruct_v5 pattern %s matches no struct type of the repository", config, one)
		}
	}

	// A walk that reads no configuration, no pattern or no struct type checks nothing.
	if len(configs) == 0 || patterns == 0 || len(names) == 0 {
		t.Fatalf("%d configurations, %d patterns and %d struct types read: the rule is checked against nothing", len(configs), patterns, len(names))
	}
}

var mutationDirective = regexp.MustCompile(`^//\s*gomutants:disable(-next-line)?(\s+[A-Z_]+(,[A-Z_]+)*)?\s+reason="((?:\\.|[^"\\])*)"`)

var missingTestReasonPattern = regexp.MustCompile(`(?i)\b(no\s+(unit\s+)?tests?|not\s+(yet\s+)?tested|untested|missing\s+(a\s+)?tests?)\b`)

func getMutationDirectives(root string) ([]string, error) {
	var found []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if name := entry.Name(); name == "node_modules" || name == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		lines, readErr := getDirectiveLines(path)
		for _, one := range lines {
			found = append(found, filepath.ToSlash(rel)+":"+one)
		}
		return readErr
	})
	return found, err
}

func getUnexplainedDirectives(directives []string) []string {
	var found []string
	for _, one := range directives {
		_, text, _ := strings.Cut(one, ": ")
		match := mutationDirective.FindStringSubmatch(text)
		if match == nil || len(strings.Fields(match[4])) < 3 || missingTestReasonPattern.MatchString(match[4]) {
			found = append(found, one)
		}
	}
	return found
}

var generatedHeader = regexp.MustCompile(`^// Code generated .* DO NOT EDIT\.$`)

func getDirectiveLines(path string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	file := fset.AddFile(path, fset.Base(), len(raw))
	var scan scanner.Scanner
	scan.Init(file, raw, nil, scanner.ScanComments)
	var found []string
	inHeader := true
	for {
		pos, tok, lit := scan.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.PACKAGE {
			inHeader = false
		}
		if tok != token.COMMENT || !strings.HasPrefix(lit, "//") {
			continue
		}
		if inHeader && generatedHeader.MatchString(lit) {
			return nil, nil
		}
		if strings.Contains(lit, "gomutants:disable") {
			found = append(found, strconv.Itoa(file.Line(pos))+": "+strings.TrimSpace(lit))
		}
	}
	return found, nil
}

func getDirectivesOverCeiling(count, ceiling int) int {
	return max(count-ceiling, 0)
}
