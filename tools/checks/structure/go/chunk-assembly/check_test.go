// Package chunkassembly is the check `go/chunk-assembly`, run on the tree with the planted violations that prove it.
// The sizes a text is cut at come from the settings, which the composition root reads. A second place that
// assembles a cut gives one settings file a second answer.
package chunkassembly

import (
	"os"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

func TestOnlyTheContainerAssemblesChunking(t *testing.T) {
	outside, inside, err := findCutAssemblies("..")
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range outside {
		t.Errorf("%s outside the composition root", one)
	}
	if len(inside) == 0 {
		t.Fatal("the composition root assembles no cut: the rule is checked against nothing")
	}
}

// The rule rejects a cut, its sizes and the text index made outside the container, under an import of another name
// too, and the note repository of the index taken there. It passes the container, a parameter of these types, a test
// file, and the same names of another package.
func TestChunkAssemblyRule_RejectsPlantedViolations(t *testing.T) {
	const (
		chunking = "import \"github.com/jiva-studio/numen/libs/core/kernel/domain/chunking\"\n\n"
		renamed  = "import cut \"github.com/jiva-studio/numen/libs/core/kernel/domain/chunking\"\n\n"
		indexing = "import \"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing\"\n\n"
	)
	root := load.WriteTreeFixture(t, map[string]string{
		"container/internal/vaultwiring/cut.go": "package vaultwiring\n\n" + chunking + "var cut = chunking.NewCutNotes(8)\n",
		"usecase/note/sizes.go":                 "package note\n\n" + chunking + "var sizes = chunking.Sizes{Large: 8}\n\nvar legible = &chunking.Legibility{}\n",
		"usecase/note/cut.go":                   "package note\n\n" + renamed + "var one = cut.CutNotes{}\n\nvar other = cut.NewCutNotes(8)\n",
		"usecase/query/index.go":                "package query\n\n" + indexing + "var index = indexing.NewIndex(indexing.IndexDeps{})\n\nvar zero = indexing.Index{}\n",
		"adapter/window/notes.go":               "package window\n\nfunc read(db interface{ Notes() int }) int { return db.Notes() }\n",
		"usecase/note/passes.go":                "package note\n\n" + chunking + "func cut(sizes chunking.Sizes, cut chunking.CutNotes) int { return sizes.Large }\n",
		"usecase/note/cut_test.go":              "package note\n\n" + chunking + "var tested = chunking.Sizes{}\n",
		"usecase/note/other.go":                 "package note\n\nimport \"example.org/chunking\"\n\nvar foreign = chunking.Sizes{}\n",
	})
	outside, inside, err := findCutAssemblies(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"adapter/window/notes.go:3 takes db.Notes()",
		"usecase/note/cut.go:5 makes chunking.CutNotes",
		"usecase/note/cut.go:7 makes chunking.NewCutNotes",
		"usecase/note/sizes.go:5 makes chunking.Sizes",
		"usecase/note/sizes.go:7 makes chunking.Legibility",
		"usecase/query/index.go:5 makes indexing.NewIndex",
		"usecase/query/index.go:7 makes indexing.Index",
	}
	if !slices.Equal(outside, want) {
		t.Errorf("the rule rejects %q, want %q", outside, want)
	}
	if want := []string{"container/internal/vaultwiring/cut.go:5 makes chunking.NewCutNotes"}; !slices.Equal(inside, want) {
		t.Errorf("the composition root makes %q, want %q", inside, want)
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}
