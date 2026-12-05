// Package layers is the check `go/layers`, run on the tree with the planted violations that prove it.
package layers

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

// The adapters depend on the core and the core depends on none of them; an adapter is
// given what it needs and takes no other adapter; assembly happens in one place.
//
// Test files are excluded: a test is external to the package it exercises and
// builds the adapters that stand in for the real ones.
func TestLayerDependenciesPointInward(t *testing.T) {
	wrong, err := findOutwardImports(load.GetDriving(t), "..")
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range wrong {
		t.Error(one)
	}
}

// TestLayerWalk_FindsThePlantedImports verifies that the walk finds a scenario that imports an
// adapter and passes the adapter that imports a port.
func TestLayerWalk_FindsThePlantedImports(t *testing.T) {
	root := load.WriteTreeFixture(t, map[string]string{
		"usecase/note/note.go":   "package note\n\nimport _ \"" + load.Module + "adapter/index\"\n",
		"adapter/index/index.go": "package index\n\nimport _ \"" + load.Module + "port\"\n",
	})
	wrong, err := findOutwardImports(load.GetDriving(t), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(wrong) != 1 || !strings.HasPrefix(wrong[0], "usecase/note reaches adapter/index") {
		t.Errorf("the walk found %v, want usecase/note reaching adapter/index only", wrong)
	}
}

// TestLayerWalk_FailsOnATreeWithoutEdges verifies that a root without an import of this module is an error, not a pass.
func TestLayerWalk_FailsOnATreeWithoutEdges(t *testing.T) {
	if _, err := findOutwardImports(load.GetDriving(t), t.TempDir()); err == nil {
		t.Error("a walk over a tree without an edge passed")
	}
}

func findOutwardImports(driving map[string]bool, root string) ([]string, error) {
	// Fails when it reads no edge.
	var wrong []string
	var read int
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		if strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		from := load.GetPackage(root, path)
		for _, one := range file.Imports {
			to, err := strconv.Unquote(one.Path.Value)
			if err != nil || !strings.HasPrefix(to, load.Module) {
				continue
			}
			read++
			if why := getRefusal(driving, from, strings.TrimPrefix(to, load.Module)); why != "" {
				wrong = append(wrong, from+" reaches "+strings.TrimPrefix(to, load.Module)+": "+why)
			}
		}
		return nil
	})
	if err == nil && read == 0 {
		err = fmt.Errorf("no import of this module read under %s: the walk checks nothing", root)
	}
	return wrong, err
}

// TestNoPackageIsImportedBelowItsLayer verifies that packages do not use layer names as import aliases.
func TestNoPackageIsImportedBelowItsLayer(t *testing.T) {
	wrong, err := findLayerAliases("..")
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range wrong {
		t.Error(one)
	}
}

// TestAliasWalk_FindsThePlantedAlias verifies that the walk finds an import aliased with a layer name.
func TestAliasWalk_FindsThePlantedAlias(t *testing.T) {
	root := load.WriteTreeFixture(t, map[string]string{
		"usecase/note/note.go":   "package note\n\nimport usecase \"" + load.Module + "usecase/vault\"\n\nvar _ = usecase.Name\n",
		"usecase/vault/vault.go": "package vault\n\nimport pathpkg \"path\"\n\nvar _ = pathpkg.Base\n\nconst Name = \"vault\"\n",
	})
	wrong, err := findLayerAliases(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(wrong) != 1 || !strings.Contains(wrong[0], "usecase/note/note.go names "+load.Module+"usecase/vault usecase") {
		t.Errorf("the walk found %v, want the alias usecase in usecase/note/note.go only", wrong)
	}
}

// TestAliasWalk_FailsOnAnEmptyTree verifies that a root without a Go file is an error, not a pass.
func TestAliasWalk_FailsOnAnEmptyTree(t *testing.T) {
	if _, err := findLayerAliases(t.TempDir()); err == nil {
		t.Error("a walk over a tree without a Go file passed")
	}
}

func findLayerAliases(root string) ([]string, error) {
	// Fails when it reads no file.
	var wrong []string
	var read int
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		read++
		for _, one := range file.Imports {
			if one.Name == nil {
				continue
			}
			if !getLayers()[one.Name.Name] {
				continue
			}
			target, err := strconv.Unquote(one.Path.Value)
			if err != nil {
				return err
			}
			wrong = append(wrong, path+" names "+target+" "+one.Name.Name)
		}
		return nil
	})
	if err == nil && read == 0 {
		err = fmt.Errorf("no Go file read under %s: the walk checks nothing", root)
	}
	return wrong, err
}

func TestLayerAliasRule_RejectsLayerNamedAliases(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "alias.go", `package p

import (
	"maps"
	usecase "`+load.Module+`usecase/note"
	adapter "`+load.Module+`adapter/index"
	vaults "`+load.Module+`usecase/vault"
	"`+load.Module+`domain"
	pathpkg "path"
)
`, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	var rejected []string
	for _, one := range file.Imports {
		if one.Name != nil && getLayers()[one.Name.Name] {
			rejected = append(rejected, one.Name.Name)
		}
	}
	if want := []string{"usecase", "adapter"}; !slices.Equal(rejected, want) {
		t.Errorf("the rule rejected %v, want %v", rejected, want)
	}
}

// holds took the name of one it does not and was given that name's baseline
// entry, and a package holding what is true of a note reached one that holds
// work.
func TestLayerRule_RefusesForbiddenEdges(t *testing.T) {
	driving := load.GetDriving(t)
	for _, one := range []struct {
		from, to  string
		isRefused bool
	}{
		// The window is given what it needs and assembles nothing, and one
		// settings file is the union of sections each adapter owns.
		{"adapter/window/editor", "container", true},
		{"adapter/settings", "internal/adapter/filesystem", true},

		// The folder holding one adapter to a window is not an adapter, so the
		// two windows are two adapters and neither is given the other.
		{"adapter/window/editor", "adapter/window/shell", true},
		{"adapter/window/shell", "adapter/window/editor", true},
		{"adapter/window/editor/pages", "adapter/window/editor", false},

		// A driven adapter runs no scenario and takes no other adapter. Which of the
		// two an adapter is does not depend on its folder: the compiler-restricted
		// folder here also serves the schema.
		{"adapter/index", "usecase/note", true},
		{"internal/adapter/filesystem", "usecase/note", true},
		{"adapter/window/theme", "usecase/note", false},
		{"adapter/window/theme", "internal/adapter/filesystem", true},
		{"internal/adapter/themefiles", "usecase/note", true},
		{"internal/adapter/themefiles", "adapter/window/theme", true},
		{"adapter/window/theme", "internal/adapter/themefiles", true},
		{"usecase/theme", "internal/adapter/themefiles", true},
		{"adapter/index/chunk", "adapter/index", false},

		// The core imports no adapter and no package that assembles one.
		{"usecase/note", "internal/adapter/trash", true},
		{"usecase/note", "container", true},
		{"usecase/note", "container/vault", true},
		{"usecase/note", "containerized", false},
		{"usecase/note", "port", false},
		{"internal/adapterlib/wire", "adapter/window/editor", true},
		{"internal/adapterlib/wire", "container", true},
		{"internal/adapterlib/wire", "internal/adapter/trash", true},
		{"internal/adapterlib/wire/pageserve", "usecase/note", false},
		{"internal/adapterlib/onnxruntime", "usecase/note", true},
		{"internal/adapterlib/onnxruntime", "internal/adapter/filesystem", true},
		{"internal/adapterlib/onnxruntime", "port", false},

		// A domain package of the core imports no other layer of it, and every layer
		// above it may import the domain.
		{"domain/plugin", "port", true},
		{"domain/plugin", "port/pluginport", true},
		{"domain/plugin", "usecase/note", true},
		{"domain/plugin", "adapter/index", true},
		{"domain/plugin", "internal/adapter/trash", true},
		{"domain/plugin", "internal/text", true},
		{"domain/plugin", "container", true},
		{"domain/plugin", "domain/settings", false},
		{"domain/settings/sub", "domain/settings", false},
		{"container", "domain/plugin", false},
		{"usecase/note", "domain/plugin", false},
		{"port/pluginport", "domain/plugin", false},
		{"adapter/window/editor", "domain/plugin", false},
		{"internal/adapter/plugin", "domain/plugin", false},

		// Fixtures build the real adapters.
		{"internal/testsupport", "adapter/index", false},

		// The composition root does none of the core's work.
		{"container", "internal/adapterlib/wire", true},
		{"container", "internal/text", true},
		{"container", "adapter/index", false},
		{"container", "usecase/run", false},
	} {
		why := getRefusal(driving, one.from, one.to)
		if one.isRefused && why == "" {
			t.Errorf("%s reaches %s and is not rejected", one.from, one.to)
		}
		if !one.isRefused && why != "" {
			t.Errorf("%s reaches %s and is rejected: %s", one.from, one.to, why)
		}
	}
}

// An adapter is driving when a file of it imports a use case or names a handler of the schema. One that builds a
// client of the schema, imports only a port, or imports a use case in a test file only is driven, and a package
// outside the adapters is neither.
func TestListDriving_ReadsTheRoleFromImportsAndHandlers(t *testing.T) {
	schema := "import \"" + load.Schema + "\"\n\n"
	root := load.WriteTreeFixture(t, map[string]string{
		"adapter/cli/cli.go":                       "package cli\n\nimport _ \"" + load.Module + "usecase/note\"\n",
		"adapter/window/text/text.go":              "package text\n\n" + schema + "var _ numenv1connect.TextServiceHandler\n",
		"adapter/index/index.go":                   "package index\n\nimport _ \"" + load.Module + "port\"\n",
		"adapter/index/index_test.go":              "package index\n\nimport _ \"" + load.Module + "usecase/note\"\n",
		"internal/adapterlib/wire/wire.go":         "package wire\n\n" + schema + "var _ = numenv1connect.NewThemeServiceHandler\n",
		"internal/adapter/plugin/bridge/bridge.go": "package bridge\n\n" + schema + "var _ = numenv1connect.NewThemeServiceClient\n",
		"usecase/note/note.go":                     "package note\n\nimport _ \"" + load.Module + "usecase/vault\"\n",
	})
	driving, err := load.ListDriving(root)
	if err != nil {
		t.Fatal(err)
	}
	got := slices.Sorted(maps.Keys(driving))
	if want := []string{"adapter/cli", "adapter/window/text", "internal/adapterlib/wire"}; !slices.Equal(got, want) {
		t.Errorf("the driving adapters are %v, want %v", got, want)
	}
	if _, err := load.ListDriving(t.TempDir()); err == nil {
		t.Error("a tree without an adapter passed")
	}
}

// Reading the tree is what the rules are checked against, so the tree has to be
// where this expects it.
func TestLayerDirectoriesExist(t *testing.T) {
	for _, item := range []string{"domain", "port", "usecase", "adapter", "internal/adapter", "internal/adapterlib"} {
		if _, err := os.Stat(load.GetPackageDir(item)); err != nil {
			t.Fatalf("%s: %v", item, err)
		}
	}
	// getPackageDir reads "domain" as the notes domain; the domain packages of the core are read here.
	if _, err := os.Stat(filepath.Join("..", "domain")); err != nil {
		t.Fatal(err)
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}
