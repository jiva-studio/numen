package pluginindex_test

import (
	"encoding/hex"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/chunking"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginindex"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const disableRecipe = "model"

func TestDisablingACollectionRemovesItsNamesTextsAndVectors(t *testing.T) {
	ctx := t.Context()
	db := openIndex(t)
	v := domain.Vault{ID: "writing"}
	if err := db.Vaults().Repository().Register(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
	reader := &pluginSourceReader{}
	sources := pluginindex.NewPluginSources(db.Chunks().Sources(), reader.Read, testsupport.GetMachine(), func() chunking.CutNotes {
		return chunking.NewCutNotes(0)
	}, nil)
	chats := source.PluginKey{Owner: "md.numen.test", Collection: "chats", GroupID: "one", SourceID: "message"}
	letters := source.PluginKey{Owner: "md.numen.test", Collection: "letters", GroupID: "one", SourceID: "message"}
	reader.text = source.PluginText{Title: "Wolves in winter", Text: "Wolves follow the trail along the river."}
	publishPluginExample(ctx, t, sources, v, chats, reader.text)
	reader.text = source.PluginText{Title: "Wolves in spring", Text: "Wolves return to the forest after the snow."}
	publishPluginExample(ctx, t, sources, v, letters, reader.text)
	saved := saveDisableVectors(t, db, v)

	both := []string{"/plugin/md.numen.test/chats/one", "/plugin/md.numen.test/letters/one"}
	checkSearches(t, db, v, both)
	if _, err := sources.SetEnabled(ctx, v, chats.Owner, chats.Collection, false); err != nil {
		t.Fatal(err)
	}
	checkSearches(t, db, v, both[1:])
	kept, err := db.Chunks().Sources().GetKeptVectors(ctx, disableRecipe, saved)
	if err != nil || len(kept) != 1 {
		t.Fatalf("stored vectors %d, error %v, want the vector of the other collection", len(kept), err)
	}
}

func saveDisableVectors(t *testing.T, db *index.DB, v domain.Vault) [][]byte {
	t.Helper()
	index := db.Chunks().Sources()
	pending, _, err := index.GetUnembeddedChunks(t.Context(), v.ID, disableRecipe, "", 10)
	if err != nil || len(pending) != 2 {
		t.Fatalf("pending chunks %+v, error %v", pending, err)
	}
	query := getDisableVector()
	hashes := make([][]byte, 0, len(pending))
	vectors := make([]vector.StoredVector, 0, len(pending))
	for _, one := range pending {
		hash, err := hex.DecodeString(one.ChunkHash)
		if err != nil {
			t.Fatal(err)
		}
		hashes = append(hashes, hash)
		vectors = append(vectors, vector.StoredVector{
			ChunkID: one.ChunkID, Path: one.Path, Hash: hash, Recipe: disableRecipe, Kind: vector.QuantizedInt8,
			Value: vector.Pack(vector.QuantizeBytes(query)), Coarse: vector.QuantizeBits(query),
		})
	}
	if err := index.SaveVectors(t.Context(), vectors); err != nil {
		t.Fatal(err)
	}
	return hashes
}

func getDisableVector() []float32 {
	value := make([]float32, 1024)
	for i := range value {
		value[i] = 1
	}
	return vector.Normalize(value)
}

func checkSearches(t *testing.T, db *index.DB, v domain.Vault, groups []string) {
	t.Helper()
	ctx := t.Context()
	kinds := []domain.SourceKind{domain.KindPlugin}
	words := source.LexicalQuery{Text: "wolves", Kinds: kinds, Limit: 10}
	names, err := db.Notes().Queries().GetScopedNameMatches(ctx, v.ID, words)
	if err != nil {
		t.Fatal(err)
	}
	search := db.Chunks().Search()
	texts, err := search.FindLexical(ctx, v.ID, words)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := search.FindCoarseCandidates(ctx, v.ID, source.CoarseQuery{Recipe: disableRecipe, Vector: getDisableVector(), Kinds: kinds, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	nearest, err := search.GetEnclosingResults(ctx, v.ID, ids)
	if err != nil {
		t.Fatal(err)
	}
	var namePaths, wantNames, wantTexts []string
	for _, one := range names {
		namePaths = append(namePaths, one.Path)
	}
	for _, group := range groups {
		wantNames = append(wantNames, group+"/one")
		wantTexts = append(wantTexts, group+"/message")
	}
	for _, found := range []struct {
		search    string
		got, want []string
	}{
		{"name", namePaths, wantNames},
		{"word", getResultPaths(texts), wantTexts},
		{"vector", getResultPaths(nearest), wantTexts},
	} {
		slices.Sort(found.got)
		if !slices.Equal(found.got, found.want) {
			t.Errorf("the %s search found %v, want %v", found.search, found.got, found.want)
		}
	}
}

func getResultPaths(found []domain.SearchResult) []string {
	paths := make([]string, len(found))
	for i, one := range found {
		paths[i] = one.Path
	}
	return paths
}
