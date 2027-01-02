package pluginindex_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/chunking"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginindex"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestCollectionRecutsAShortAnswerWithoutRequestingAVector(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := openIndex(t)
	v := domain.Vault{ID: "writing"}
	if err := db.Vaults().Repository().Register(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
	key := source.PluginKey{Owner: "md.numen.test", Collection: "texts", GroupID: "one", SourceID: "message"}
	path, err := source.BuildPluginPath(key)
	if err != nil {
		t.Fatal(err)
	}
	reader := &pluginSourceReader{text: source.PluginText{Title: "Answer", Text: "  1986\n"}}
	cut := func() chunking.CutNotes { return chunking.NewCutNotes(0) }
	old := domain.Source{FileStat: domain.FileStat{Path: path, Kind: domain.KindPlugin, Size: int64(len(reader.text.Text))},
		ContentHash: getPluginHash(reader.text.Text), Recipe: chunking.GetTextVersionRecipe(cut().Sizes)}
	records := db.Chunks().Sources()
	if err := records.SaveExtraction(ctx, v.ID, domain.SourceChunks{Source: old}); err != nil {
		t.Fatal(err)
	}
	wakes := 0
	for range 2 {
		sources := pluginindex.NewPluginSources(records, reader.Read, testsupport.GetMachine(), cut, func(domain.VaultID) {
			wakes++
		})
		publishPluginExample(ctx, t, sources, v, key, reader.text)
	}
	if wakes != 1 {
		t.Errorf("two passes woke embedding %d times, want once", wakes)
	}
	const recipe = "model"
	if _, err := db.Chunks().VectorIndex().ApplyMinChunkLength(ctx, 5, recipe); err != nil {
		t.Fatal(err)
	}
	pending, _, err := records.GetUnembeddedChunks(ctx, v.ID, recipe, "", 10)
	if err != nil || len(pending) != 0 {
		t.Errorf("pending chunks = %v, error = %v, want none", pending, err)
	}
	found, err := db.Chunks().Search().FindLexical(ctx, v.ID, source.LexicalQuery{
		Text: "1986", Kinds: []domain.SourceKind{domain.KindPlugin}, Limit: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].Path != path || found[0].Start != 2 || found[0].Length != 4 {
		t.Errorf("answer search = %+v, want one hit at byte 2 for 4 bytes", found)
	}
}

func TestPluginSourcesRecutUnchangedTextWhenTheLimitChanges(t *testing.T) {
	ctx := t.Context()
	db := openIndex(t)
	v := domain.Vault{ID: "writing"}
	if err := db.Vaults().Repository().Register(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
	key := source.PluginKey{Owner: "md.numen.test", Collection: "texts", GroupID: "one", SourceID: "message"}
	reader := &pluginSourceReader{text: source.PluginText{Title: "Field notes", Text: strings.Repeat("Wolves follow the trail. ", 10)}}
	tokens := 0
	cut := func() chunking.CutNotes { return chunking.NewCutNotes(tokens) }
	wakes := 0
	open := func() *pluginindex.PluginSources {
		return pluginindex.NewPluginSources(db.Chunks().Sources(), reader.Read, testsupport.GetMachine(), cut, func(domain.VaultID) {
			wakes++
		})
	}
	sources := open()
	first := publishPluginExample(ctx, t, sources, v, key, reader.text)
	checkPluginRecipe(t, db, v, key, first.Hash, cut())
	publishPluginExample(ctx, t, open(), v, key, reader.text)
	if wakes != 1 {
		t.Fatalf("unchanged restart woke embedding %d times", wakes)
	}

	tokens = 40
	second := publishPluginExample(ctx, t, sources, v, key, reader.text)
	if second.Generation == first.Generation || second.Hash != first.Hash {
		t.Fatalf("expected a new generation for the same text: %+v, %+v", first, second)
	}
	if err := sources.Publish(ctx, v, first); !errors.Is(err, source.ErrPluginSourceUnavailable) {
		t.Fatalf("publication from the old generation: %v", err)
	}
	checkPluginRecipe(t, db, v, key, second.Hash, cut())

	tokens = 25
	publishPluginExample(ctx, t, open(), v, key, reader.text)
	checkPluginRecipe(t, db, v, key, first.Hash, cut())
	if wakes != 3 {
		t.Fatalf("changed recipe woke embedding %d times", wakes)
	}
}

func checkPluginRecipe(t *testing.T, db *index.DB, v domain.Vault, key source.PluginKey, hash string, cut chunking.CutNotes) {
	t.Helper()
	path, err := source.BuildPluginPath(key)
	if err != nil {
		t.Fatal(err)
	}
	records := db.Chunks().Sources()
	text, exists, err := records.GetSourceText(t.Context(), v.ID, path)
	if err != nil || !exists || text.ContentHash != hash || text.Recipe != chunking.GetCollectionRecipe(cut.Sizes) {
		t.Fatalf("indexed message: %+v, %v, %v", text, exists, err)
	}
	chunks, _, err := records.GetUnembeddedChunks(t.Context(), v.ID, "model", "", 20)
	if err != nil || len(chunks) == 0 {
		t.Fatalf("pending chunks: %v, %v", chunks, err)
	}
	for _, chunk := range chunks {
		if chunk.Length > cut.Sizes.Limit {
			t.Fatalf("chunk length %d exceeds %d", chunk.Length, cut.Sizes.Limit)
		}
	}
	key.SourceID = key.GroupID
	name, err := source.BuildPluginPath(key)
	if err != nil {
		t.Fatal(err)
	}
	title, exists, err := records.GetSourceText(t.Context(), v.ID, name)
	if err != nil || !exists || title.Recipe != "" {
		t.Fatalf("name-only source: %+v, %v, %v", title, exists, err)
	}
}
