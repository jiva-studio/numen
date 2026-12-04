// Package gomodreplace is the check `go/gomod-replace`, run on the tree with the planted violations that prove it.
package gomodreplace

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/mod/modfile"
)

// getUnreplacedRequirements returns the requirements of the go.mod of the module in dir that name a module of
// the workspace without a replace that builds it from that module's folder. workspace maps the path of each
// module of the workspace to its folder. A pinned commit of a module of this repository builds a copy that is
// not the code beside it, so `go build` in the module's own folder and `go test` under go.work compile two
// different versions of the same library.
func getUnreplacedRequirements(dir string, file *modfile.File, workspace map[string]string) []string {
	replaced := map[string]string{}
	for _, one := range file.Replace {
		if one.New.Version == "" {
			replaced[one.Old.Path] = filepath.Clean(filepath.Join(dir, filepath.FromSlash(one.New.Path)))
		}
	}
	var found []string
	for _, one := range file.Require {
		folder, isWorkspace := workspace[one.Mod.Path]
		if !isWorkspace {
			continue
		}
		if built, ok := replaced[one.Mod.Path]; !ok || built != folder {
			found = append(found, "go.mod:"+strconv.Itoa(one.Syntax.Start.Line)+" requires "+one.Mod.Path+" "+one.Mod.Version+" and builds it from no replace to its folder")
		}
	}
	return found
}

// readWorkspace returns the go.mod of each module of go.work by its folder, and the folder of each by its path.
func readWorkspace(t *testing.T) (map[string]*modfile.File, map[string]string) {
	t.Helper()
	files := map[string]*modfile.File{}
	folders := map[string]string{}
	for _, dir := range load.ListWorkspaceModules(t) {
		file := load.ReadGoMod(t, filepath.Join(dir, "go.mod"))
		files[dir] = file
		folders[load.GetModulePath(file)] = filepath.Clean(dir)
	}
	return files, folders
}

// isPlugin reports a plugin module: a plugin requires the libraries of this repository at a published version
// and builds none from a folder (go/plugin-gomod), so go.work alone joins it to them.
func isPlugin(dir string) bool {
	root, err := filepath.Abs(load.RepoRootDir)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(root, dir)
	return err == nil && strings.HasPrefix(filepath.ToSlash(rel), "plugins/")
}

// Every module of go.work that is not a plugin builds each module of the workspace it requires from that
// module's folder.
func TestWorkspaceModulesBuildEachOtherFromTheirFolders(t *testing.T) {
	files, folders := readWorkspace(t)
	read := 0
	dirs := make([]string, 0, len(files))
	for dir := range files {
		dirs = append(dirs, dir)
	}
	slices.Sort(dirs)
	for _, dir := range dirs {
		if isPlugin(dir) {
			continue
		}
		read++
		for _, one := range getUnreplacedRequirements(dir, files[dir], folders) {
			t.Errorf("%s/%s", dir, one)
		}
	}
	if read == 0 {
		t.Fatal("no module of go.work read: the rule is checked against nothing")
	}
}

// The rule rejects a module of the workspace pinned to a commit, indirect or not, and one replaced by a folder
// that is not its own, and passes one replaced by its folder and a third-party module.
func TestReplaceRule_RejectsPinnedWorkspaceModules(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "libs", "core", "kernel")
	workspace := map[string]string{
		load.NumenRoot + "libs/shared/licensing": filepath.Join(root, "libs", "shared", "licensing"),
		load.NumenRoot + "libs/shared/note":      filepath.Join(root, "libs", "shared", "note"),
		load.NumenRoot + "libs/shared/identity":  filepath.Join(root, "libs", "shared", "identity"),
		load.NumenRoot + "libs/shared/onnx":      filepath.Join(root, "libs", "shared", "onnx"),
	}
	text := "module " + load.NumenRoot + "libs/core/kernel\n\ngo 1.26\n\nrequire (\n" +
		"\t" + load.NumenRoot + "libs/shared/licensing v0.0.0-20261127113406-6f5033c49490\n" +
		"\t" + load.NumenRoot + "libs/shared/note v0.0.0\n" +
		"\t" + load.NumenRoot + "libs/shared/identity v0.0.0\n" +
		"\t" + load.NumenRoot + "libs/shared/onnx v0.0.0-20261127113406-6f5033c49490 // indirect\n" +
		"\tgolang.org/x/text v0.44.0\n)\n\n" +
		"replace " + load.NumenRoot + "libs/shared/note => ../../shared/note\n\n" +
		"replace " + load.NumenRoot + "libs/shared/identity => ../../shared/other\n"
	file, err := modfile.Parse("go.mod", []byte(text), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"go.mod:6 requires " + load.NumenRoot + "libs/shared/licensing v0.0.0-20261127113406-6f5033c49490 and builds it from no replace to its folder",
		"go.mod:8 requires " + load.NumenRoot + "libs/shared/identity v0.0.0 and builds it from no replace to its folder",
		"go.mod:9 requires " + load.NumenRoot + "libs/shared/onnx v0.0.0-20261127113406-6f5033c49490 and builds it from no replace to its folder",
	}
	if got := getUnreplacedRequirements(dir, file, workspace); !slices.Equal(got, want) {
		t.Errorf("the rule rejects %v, want %v", got, want)
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}
