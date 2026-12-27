package embedchunks_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/libraryfake"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/sourcefake"
)

// servedBy is an embedder whose model names the connection it came from: the type of the connection
// with its address.
type servedBy struct {
	*embedder
	from string
}

func (s servedBy) Describe() searchsource.Description {
	model := s.embedder.Describe()
	model.SourceRecipe = s.from + "|" + model.SourceRecipe
	return model
}

// A model of another width at another address is another recipe: the index is fitted to the new width,
// every chunk is embedded again, and the vectors of the old recipe stay stored beside the new ones until
// a rebuild deletes them.
func TestEmbeddingWithAnotherWidthAndAddressWritesNewVectorsAndKeepsTheOldOnes(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index, shelf := openChunkIndex(t), libraryfake.NewLibrary()
	shelf.Put(bookPath, domain.KindFile, libraryfake.CreateBook(t, "A Book", libraryfake.GetDistinctWords(libraryfake.GetSanskrit(), 900)), 1)
	small := cutBooks(t, index, shelf, libraryfake.GetFirst())

	narrow := servedBy{&embedder{dims: 8}, "md.numen.connections.llm/openai https://api.openai.com/v1"}
	large := servedBy{&embedder{dims: 16}, "md.numen.connections.llm/openai-compatible http://127.0.0.1:11434/v1"}
	if narrow.Describe().Recipe() == large.Describe().Recipe() {
		t.Fatal("two widths at two addresses share one recipe")
	}

	index.fit(t, narrow, false)
	embed := newEmbed(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index, sourcefake.Wrap(narrow))
	embed.BatchCharacters = 4000
	if _, err := embed.EmbedWithProgress(ctx, libraryfake.GetFirst(), nil, nil); err != nil {
		t.Fatal(err)
	}

	index.fit(t, large, false)
	embed = newEmbed(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index, sourcefake.Wrap(large))
	embed.BatchCharacters = 4000
	res, err := embed.EmbedWithProgress(ctx, libraryfake.GetFirst(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Embedded != len(small) || res.Reused != 0 {
		t.Errorf("the second run embedded %d and reused %d of %d chunks, want all embedded again", res.Embedded, res.Reused, len(small))
	}
	index.checkEmbeddedOnce(t, libraryfake.GetFirst(), narrow, small)
	index.checkEmbeddedOnce(t, libraryfake.GetFirst(), large, small)

	index.fit(t, large, true)
	if got := index.countEmbeddedChunks(t, libraryfake.GetFirst(), narrow); got != 0 {
		t.Errorf("%d chunks carry a vector of the old recipe after a rebuild, want none", got)
	}
	if got := index.countEmbeddedChunks(t, libraryfake.GetFirst(), large); got != len(small) {
		t.Errorf("%d chunks carry a vector of the new recipe after a rebuild, want %d", got, len(small))
	}
}
