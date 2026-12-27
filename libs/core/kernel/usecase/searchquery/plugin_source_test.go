package searchquery_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
	searchquerydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const messagePath = "/plugin/example/messages/group/one"

func newMessageWorld(t *testing.T) world {
	t.Helper()
	w := newWorld(t, map[string]string{
		"lists/Shopping list.md": "Buy milk and bread.",
		"archive/Old list.md":    "Buy milk and eggs.",
	})
	message := chunk.Chunk{Text: "milk", Length: 4, Small: []chunk.Chunk{{Text: "milk", Length: 4}}}
	src := chunk.Source{Path: messagePath, Kind: string(domain.KindPlugin), Size: 4, MTime: 1, ContentHash: "h"}
	if err := w.db.Chunks().Repository().SaveExtraction(t.Context(), w.v.ID, src, []chunk.Chunk{message}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"lists/Shopping list.md", "archive/Old list.md"} {
		w.cutBySize(t, p, 400)
		w.vectorize(t, p, func(chunk.Record) []float32 { return newVector(dimensions / 8) })
	}
	w.vectorize(t, messagePath, func(chunk.Record) []float32 { return newVector(0) })
	return w
}

func TestAQueryReturnsNoTextOfAPlugin(t *testing.T) {
	w := newMessageWorld(t)
	const list, old = "lists/Shopping list.md", "archive/Old list.md"
	for text, want := range map[string][]string{
		`words("milk")`: {old, list},
		`words("milk") && path.startsWith("lists/")`:        {list},
		`words("milk") && !path.startsWith("archive/")`:     {list},
		`meaning("drinks")`:                                 {old, list},
		`meaning("drinks") && path.startsWith("lists/")`:    {list},
		`meaning("drinks") && !path.startsWith("archive/")`: {list},
		`size > 0`:                  {old, list},
		`path.startsWith("lists/")`: {list},
		`kind == "file"`:            nil,
	} {
		t.Run(text, func(t *testing.T) {
			find := w.newFind(texts{"drinks": newVector(0)})
			got, err := find.Execute(t.Context(), w.v, searchquerydomain.Request{Text: text})
			if err != nil {
				t.Fatal(err)
			}
			paths := getPaths(got)
			slices.Sort(paths)
			if !slices.Equal(paths, want) {
				t.Errorf("found %v, want %v", paths, want)
			}
		})
	}
}

func TestMatchingTextsOfAPluginTakeNoPlaceOfANoteInAQueryByWords(t *testing.T) {
	w := newMessageWorld(t)
	find := w.newFind(nil)
	find.Limits.CandidatesPerCondition = 1
	got, err := find.Execute(t.Context(), w.v, searchquerydomain.Request{Text: `words("milk")`})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Results) != 1 || got.Results[0].Document.Path == messagePath {
		t.Errorf("found %v, want one note", getPaths(got))
	}
}
