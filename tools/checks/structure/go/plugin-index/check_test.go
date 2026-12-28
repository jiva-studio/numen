// Package pluginindex is the check `go/plugin-index`, run on the tree with the planted violations that prove it.
// The script that writes the plugin index and the Go reader of a manifest are two readers of one file.
package pluginindex

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/catalog"
	"github.com/jiva-studio/numen/libs/plugin/catalog/indexsource"
	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

func writePluginIndex(t *testing.T, root string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), indexsource.FileName)
	command := exec.CommandContext(t.Context(), "node", filepath.Join("tools", "build-plugin-index", "build.mjs"), "--out", path)
	command.Dir = root
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("the plugin index was not written: %v\n%s", err, output)
	}
	return path
}

// The catalog reads the same entry of each plugin from the index as from the manifest of the plugin.
func TestThePluginIndexHoldsTheEntriesOfTheManifests(t *testing.T) {
	root, err := filepath.Abs(load.RepoRootDir)
	if err != nil {
		t.Fatal(err)
	}
	manifests, err := indexsource.New(nil, []string{filepath.Join(root, "plugins")}).List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(manifests) == 0 {
		t.Fatal("no manifest found under the plugins: the rule is checked against nothing")
	}
	index, err := indexsource.New([]string{writePluginIndex(t, root)}, nil).List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range getEntryDifferences(index, manifests) {
		t.Error(one)
	}
}

// The rule rejects a plugin the index lacks, a plugin only the index holds and an entry that differs, and passes
// equal entries in another order.
func TestPluginIndexRule_RejectsAnIndexThatDiffersFromTheManifests(t *testing.T) {
	lamp := catalog.Entry{ID: "org.example.lamp", Name: "Lamp"}
	wick := catalog.Entry{ID: "org.example.wick", Name: "Wick"}
	manifests := []catalog.Entry{lamp, wick}
	if got := getEntryDifferences([]catalog.Entry{wick, lamp}, manifests); len(got) != 0 {
		t.Errorf("equal entries differ: %v", got)
	}

	renamed := wick
	renamed.Name = "Candle"
	index := []catalog.Entry{renamed, {ID: "org.example.oil"}}
	want := []string{
		"the index lacks org.example.lamp",
		"the entry of org.example.wick in the index differs from its manifest",
		"the index holds org.example.oil, which has no manifest",
	}
	if got := getEntryDifferences(index, manifests); !slices.Equal(got, want) {
		t.Errorf("the rule rejects %q, want %q", got, want)
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}
