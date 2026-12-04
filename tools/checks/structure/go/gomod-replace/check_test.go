// Package gomodreplace is the check `go/gomod-replace`, run on the tree with the planted violations that prove it.
//
// A pinned commit of a module of this repository builds a copy that is not the code beside it, so `go build` in
// the module's own folder and `go test` under go.work compile two different versions of the same library.
// Plugins are not read: a plugin requires the libraries of this repository at a published version and builds
// none from a folder (go/plugin-gomod), so go.work alone joins it to them.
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
	"golang.org/x/mod/module"
)

// getReplace returns the replace of file that applies to required: the one for its version, else the one for every
// version of its path, as the go command chooses.
func getReplace(file *modfile.File, required module.Version) *modfile.Replace {
	var forEveryVersion *modfile.Replace
	for _, one := range file.Replace {
		switch {
		case one.Old.Path != required.Path:
		case one.Old.Version == required.Version:
			return one
		case one.Old.Version == "":
			forEveryVersion = one
		}
	}
	return forEveryVersion
}

func getUnreplacedRequirements(dir string, file *modfile.File, workspace map[string]string) []string {
	var found []string
	for _, one := range file.Require {
		folder, isWorkspace := workspace[one.Mod.Path]
		if !isWorkspace {
			continue
		}
		replace := getReplace(file, one.Mod)
		if replace == nil || replace.New.Version != "" || filepath.Clean(filepath.Join(dir, filepath.FromSlash(replace.New.Path))) != folder {
			found = append(found, "go.mod:"+strconv.Itoa(one.Syntax.Start.Line)+" requires "+one.Mod.Path+" "+one.Mod.Version+" and builds it from no replace to its folder")
		}
	}
	return found
}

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

// The rule rejects a module of the workspace pinned to a commit, indirect or not, one replaced by a folder that is
// not its own, one replaced only at another version and one whose replace for its version names a module version,
// and passes one replaced by its folder for every version or for its version, and a third-party module.
func TestReplaceRule_RejectsPinnedWorkspaceModules(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "libs", "core", "kernel")
	workspace := map[string]string{
		load.NumenRoot + "libs/shared/licensing":    filepath.Join(root, "libs", "shared", "licensing"),
		load.NumenRoot + "libs/shared/note":         filepath.Join(root, "libs", "shared", "note"),
		load.NumenRoot + "libs/shared/identity":     filepath.Join(root, "libs", "shared", "identity"),
		load.NumenRoot + "libs/shared/onnx":         filepath.Join(root, "libs", "shared", "onnx"),
		load.NumenRoot + "libs/shared/rerank":       filepath.Join(root, "libs", "shared", "rerank"),
		load.NumenRoot + "libs/shared/result":       filepath.Join(root, "libs", "shared", "result"),
		load.NumenRoot + "libs/shared/syncprotocol": filepath.Join(root, "libs", "shared", "syncprotocol"),
	}
	text := "module " + load.NumenRoot + "libs/core/kernel\n\ngo 1.26\n\nrequire (\n" +
		"\t" + load.NumenRoot + "libs/shared/licensing v0.0.0-20261127113406-6f5033c49490\n" +
		"\t" + load.NumenRoot + "libs/shared/note v0.0.0\n" +
		"\t" + load.NumenRoot + "libs/shared/identity v0.0.0\n" +
		"\t" + load.NumenRoot + "libs/shared/onnx v0.0.0-20261127113406-6f5033c49490 // indirect\n" +
		"\t" + load.NumenRoot + "libs/shared/rerank v0.0.0\n" +
		"\t" + load.NumenRoot + "libs/shared/result v0.0.0\n" +
		"\t" + load.NumenRoot + "libs/shared/syncprotocol v0.0.0\n" +
		"\tgolang.org/x/text v0.44.0\n)\n\n" +
		"replace " + load.NumenRoot + "libs/shared/note => ../../shared/note\n\n" +
		"replace " + load.NumenRoot + "libs/shared/identity => ../../shared/other\n\n" +
		"replace " + load.NumenRoot + "libs/shared/rerank v0.0.1 => ../../shared/rerank\n\n" +
		"replace " + load.NumenRoot + "libs/shared/result v0.0.0 => ../../shared/result\n\n" +
		"replace " + load.NumenRoot + "libs/shared/syncprotocol => ../../shared/syncprotocol\n\n" +
		"replace " + load.NumenRoot + "libs/shared/syncprotocol v0.0.0 => example.com/syncprotocol v1.0.0\n"
	file, err := modfile.Parse("go.mod", []byte(text), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"go.mod:6 requires " + load.NumenRoot + "libs/shared/licensing v0.0.0-20261127113406-6f5033c49490 and builds it from no replace to its folder",
		"go.mod:8 requires " + load.NumenRoot + "libs/shared/identity v0.0.0 and builds it from no replace to its folder",
		"go.mod:9 requires " + load.NumenRoot + "libs/shared/onnx v0.0.0-20261127113406-6f5033c49490 and builds it from no replace to its folder",
		"go.mod:10 requires " + load.NumenRoot + "libs/shared/rerank v0.0.0 and builds it from no replace to its folder",
		"go.mod:12 requires " + load.NumenRoot + "libs/shared/syncprotocol v0.0.0 and builds it from no replace to its folder",
	}
	if got := getUnreplacedRequirements(dir, file, workspace); !slices.Equal(got, want) {
		t.Errorf("the rule rejects %v, want %v", got, want)
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}
