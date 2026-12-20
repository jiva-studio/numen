package pluginadapterlayers

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

const pluginRootImportPath = "github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"

func getPluginRootImports(dir string) ([]string, error) {
	var found []string
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range file.Imports {
			if to, err := strconv.Unquote(imp.Path.Value); err == nil && to == pluginRootImportPath {
				found = append(found, path)
			}
		}
		return nil
	})
	return found, err
}

func getDirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names
}

// findSideImports walks the plugin adapter and the host packages under the kernel folder root and returns each import
// that crosses the sides: a bridge (a package of internal/adapter/plugin named <x>bridge) that imports another bridge
// or a host package (one of adapter/plugin), and a host package that imports a bridge or the shared bridge package.
func findSideImports(root string) ([]string, error) {
	var found []string
	for _, dir := range []string{"internal/adapter/plugin", "adapter/plugin"} {
		err := filepath.WalkDir(filepath.Join(root, filepath.FromSlash(dir)), func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			from := load.GetPackage(root, path)
			for _, imp := range file.Imports {
				to, err := strconv.Unquote(imp.Path.Value)
				if err != nil || !strings.HasPrefix(to, load.Module) {
					continue
				}
				to = strings.TrimPrefix(to, load.Module)
				if why := getSideRefusal(from, to); why != "" {
					found = append(found, from+" reaches "+to+": "+why)
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	slices.Sort(found)
	return slices.Compact(found), nil
}

func getSideRefusal(from, to string) string {
	switch {
	case getBridgeName(from) != "":
		if other := getBridgeName(to); other != "" && other != getBridgeName(from) {
			return "a bridge to a plugin does not use another bridge"
		}
		if strings.HasPrefix(to, "adapter/plugin/") {
			return "a bridge to a plugin does not use the host side that serves plugin calls"
		}
	case strings.HasPrefix(from, "adapter/plugin/"):
		if getBridgeName(to) != "" || load.IsUnder(to, "internal/adapter/plugin/bridge") {
			return "the host side that serves plugin calls does not use the bridges to a plugin"
		}
	}
	return ""
}

// getBridgeName returns the bridge a package of the kernel belongs to, or "" for a package outside every bridge.
func getBridgeName(pkg string) string {
	rest, found := strings.CutPrefix(pkg, "internal/adapter/plugin/")
	if !found {
		return ""
	}
	name, _, _ := strings.Cut(rest, "/")
	if name == "bridge" || !strings.HasSuffix(name, "bridge") {
		return ""
	}
	return name
}
