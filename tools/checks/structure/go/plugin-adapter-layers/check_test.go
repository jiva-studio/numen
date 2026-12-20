// Package pluginadapterlayers is the check `go/plugin-adapter-layers`, run on the tree with the planted violations that prove it.
package pluginadapterlayers

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

func TestNoPluginSubpackageImportsThePluginRoot(t *testing.T) {
	root := "../internal/adapter/plugin"
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		found, err := getPluginRootImports(filepath.Join(root, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range found {
			t.Errorf("%s imports the plugin root package: the root assembles its subpackages, and they never reach back up to it", path)
		}
	}
}

func TestPluginRootImportIsFoundInASubpackage(t *testing.T) {
	dir := t.TempDir()
	source := "package sample\n\nimport _ \"" + pluginRootImportPath + "\"\n"
	if err := os.WriteFile(filepath.Join(dir, "sample.go"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sample_test.go"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	found, err := getPluginRootImports(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || filepath.Base(found[0]) != "sample.go" {
		t.Errorf("found %v, want only sample.go", found)
	}
}

// The two sides of the plugin adapter import nothing of each other, and no bridge imports another bridge.
func TestNoPluginSideImportsTheOtherSide(t *testing.T) {
	hosts := getDirNames(t, "../adapter/plugin")
	bridges := slices.DeleteFunc(getDirNames(t, "../internal/adapter/plugin"), func(name string) bool {
		return getBridgeName("internal/adapter/plugin/"+name) == ""
	})
	if len(bridges) == 0 || len(hosts) == 0 {
		t.Fatalf("found bridges %v and hosts %v: the plugin adapter is not being read", bridges, hosts)
	}
	found, err := findSideImports("..")
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range found {
		t.Error(one)
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}

// A bridge is a package of internal/adapter/plugin whose name ends in bridge, and a host package is one of adapter/plugin,
// so a new bridge and a new host package are held to the rule without an edit of it. A bridge uses the shared bridge
// package, its own subpackages and the rest of the plugin adapter; a test file is not read.
func TestPluginSideRule_FindsTheImportsOfANewBridgeAndHost(t *testing.T) {
	core := load.Module
	root := load.WriteTreeFixture(t, map[string]string{
		"internal/adapter/plugin/newbridge/call.go": "package newbridge\n\nimport (\n" +
			"\t_ \"" + core + "internal/adapter/plugin/commandbridge\"\n" +
			"\t_ \"" + core + "adapter/plugin/newhost\"\n" +
			"\t_ \"" + core + "internal/adapter/plugin/bridge\"\n" +
			"\t_ \"" + core + "internal/adapter/plugin/transport\"\n)\n",
		"internal/adapter/plugin/newbridge/call_test.go":   "package newbridge\n\nimport _ \"" + core + "internal/adapter/plugin/commandbridge\"\n",
		"internal/adapter/plugin/newbridge/inner/inner.go": "package inner\n\nimport _ \"" + core + "internal/adapter/plugin/newbridge\"\n",
		"internal/adapter/plugin/lifecycle/run.go":         "package lifecycle\n\nimport _ \"" + core + "internal/adapter/plugin/commandbridge\"\n",
		"adapter/plugin/newhost/serve.go": "package newhost\n\nimport (\n" +
			"\t_ \"" + core + "internal/adapter/plugin/bridge\"\n" +
			"\t_ \"" + core + "internal/adapter/plugin/newbridge\"\n" +
			"\t_ \"" + core + "usecase/vault\"\n)\n",
	})
	found, err := findSideImports(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"adapter/plugin/newhost reaches internal/adapter/plugin/bridge: the host side that serves plugin calls does not use the bridges to a plugin",
		"adapter/plugin/newhost reaches internal/adapter/plugin/newbridge: the host side that serves plugin calls does not use the bridges to a plugin",
		"internal/adapter/plugin/newbridge reaches adapter/plugin/newhost: a bridge to a plugin does not use the host side that serves plugin calls",
		"internal/adapter/plugin/newbridge reaches internal/adapter/plugin/commandbridge: a bridge to a plugin does not use another bridge",
	}
	if !slices.Equal(found, want) {
		t.Errorf("the rule refuses %v, want %v", found, want)
	}
}
