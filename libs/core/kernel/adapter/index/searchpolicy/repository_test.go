package searchpolicy_test

import (
	"encoding/hex"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const (
	recipe      = "model"
	otherRecipe = "other-model"
)

func getVault() domain.Vault { return domain.Vault{ID: "01VAULTA"} }

func getOtherVault() domain.Vault { return domain.Vault{ID: "01VAULTB"} }

func openIndex(t *testing.T, path string) *index.DB {
	t.Helper()
	db, err := index.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	for _, v := range []domain.Vault{getVault(), getOtherVault()} {
		if err := db.Vaults().Repository().Register(t.Context(), v.ID); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func saveBook(t *testing.T, db *index.DB, vault domain.Vault, path string) {
	t.Helper()
	err := db.Chunks().Repository().SaveExtraction(t.Context(), vault.ID, chunk.Source{Path: path, Kind: "book"}, []chunk.Chunk{{
		Length: 100, Text: path, Small: []chunk.Chunk{
			{Length: 50, Text: path + " opening"},
			{Start: 50, Length: 50, Text: path + " middle"},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
}

func embedChunks(t *testing.T, db *index.DB, vault domain.Vault) {
	t.Helper()
	unembedded, err := db.Chunks().Vectors().GetUnembeddedChunks(t.Context(), vault.ID, recipe, chunk.Cursor{}, 100)
	if err != nil {
		t.Fatal(err)
	}
	vectors := make([]chunk.Vector, 0, len(unembedded))
	for _, c := range unembedded {
		hash, err := hex.DecodeString(c.ChunkHash)
		if err != nil {
			t.Fatal(err)
		}
		vectors = append(vectors, chunk.Vector{
			Chunk: c.Chunk, Hash: hash, Recipe: recipe, Value: make([]byte, 1024), Coarse: make([]byte, 128),
		})
	}
	if err := db.Chunks().Repository().SaveVectors(t.Context(), vectors); err != nil {
		t.Fatal(err)
	}
}

func TestFloor_SavesReplacesAndDeletes(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	floors := openIndex(t, indexfile.GetPath(t)).Vaults().SearchFloors()

	if _, found, err := floors.ReadFloor(ctx, getVault(), recipe); err != nil || found {
		t.Fatalf("a floor was found before any was written: %v, %v", found, err)
	}
	for _, floor := range []float64{0.55, 0.61} {
		if err := floors.WriteFloor(ctx, getVault(), recipe, floor); err != nil {
			t.Fatal(err)
		}
		if got, found, err := floors.ReadFloor(ctx, getVault(), recipe); err != nil || !found || got != floor {
			t.Fatalf("read after a write of %v: %v, %v, %v", floor, got, found, err)
		}
	}
	for range 2 {
		if err := floors.DeleteFloor(ctx, getVault(), recipe); err != nil {
			t.Fatal(err)
		}
		if _, found, err := floors.ReadFloor(ctx, getVault(), recipe); err != nil || found {
			t.Errorf("the floor is found after a delete: %v, %v", found, err)
		}
	}
}

func TestFloor_BelongsToOneVaultAndRecipe(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	floors := openIndex(t, indexfile.GetPath(t)).Vaults().SearchFloors()
	if err := floors.WriteFloor(ctx, getVault(), recipe, 0.5); err != nil {
		t.Fatal(err)
	}

	if _, found, err := floors.ReadFloor(ctx, getOtherVault(), recipe); err != nil || found {
		t.Errorf("another vault found a floor: %v, %v", found, err)
	}
	if _, found, err := floors.ReadFloor(ctx, getVault(), otherRecipe); err != nil || found {
		t.Errorf("another recipe found a floor: %v, %v", found, err)
	}
	if err := floors.DeleteFloor(ctx, getOtherVault(), recipe); err != nil {
		t.Fatal(err)
	}
	if err := floors.DeleteFloor(ctx, getVault(), otherRecipe); err != nil {
		t.Fatal(err)
	}
	if _, found, err := floors.ReadFloor(ctx, getVault(), recipe); err != nil || !found {
		t.Errorf("deleting another floor removed this one: %v, %v", found, err)
	}
}

func TestFloor_SurvivesReopeningTheIndex(t *testing.T) {
	t.Parallel()
	path := indexfile.GetPath(t)
	first := openIndex(t, path)
	if err := first.Vaults().SearchFloors().WriteFloor(t.Context(), getVault(), recipe, 0.5); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	got, found, err := openIndex(t, path).Vaults().SearchFloors().ReadFloor(t.Context(), getVault(), recipe)
	if err != nil || !found || got != 0.5 {
		t.Errorf("after reopening: %v, %v, %v", got, found, err)
	}
}

func TestListSmallChunkVectors_ReturnsEmbeddedSmallChunksOfTheVault(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := openIndex(t, indexfile.GetPath(t))
	saveBook(t, db, getVault(), "library/one.epub")
	saveBook(t, db, getVault(), "library/two.epub")
	saveBook(t, db, getOtherVault(), "library/three.epub")
	embedChunks(t, db, getVault())
	embedChunks(t, db, getOtherVault())
	saveBook(t, db, getVault(), "library/bare.epub")
	floors := db.Vaults().SearchFloors()

	got, err := floors.ListSmallChunkVectors(ctx, getVault(), recipe, 100)
	if err != nil {
		t.Fatal(err)
	}
	paths := make([]string, 0, len(got))
	sources := map[int64]string{}
	for _, sampled := range got {
		paths = append(paths, sampled.Path)
		sources[sampled.Source] = sampled.Path
		if len(sampled.Vector) != 1024 {
			t.Errorf("a chunk has %d dimensions, want 1024", len(sampled.Vector))
		}
	}
	slices.Sort(paths)
	want := []string{"library/one.epub", "library/one.epub", "library/two.epub", "library/two.epub"}
	if !slices.Equal(paths, want) || len(sources) != 2 {
		t.Errorf("sampled %v of sources %v, want %v", paths, sources, want)
	}

	if other, err := floors.ListSmallChunkVectors(ctx, getVault(), otherRecipe, 100); err != nil || len(other) != 0 {
		t.Errorf("another recipe sampled %d chunks: %v", len(other), err)
	}
	if limited, err := floors.ListSmallChunkVectors(ctx, getVault(), recipe, 3); err != nil || len(limited) != 3 {
		t.Errorf("a limit of 3 sampled %d chunks: %v", len(limited), err)
	}
}

// A vault id and a recipe with SQL in them are bound as values: the floor is stored under that
// exact text, and the table is still there afterwards.
func TestRepository_BindsValuesAsParameters(t *testing.T) {
	db := openIndex(t, indexfile.GetPath(t))

	vault := domain.Vault{ID: "x'; DROP TABLE search_floors; --"}
	recipe := "r' OR '1'='1"
	floors := db.Vaults().SearchFloors()
	if err := floors.WriteFloor(t.Context(), vault, recipe, 0.25); err != nil {
		t.Fatal(err)
	}
	got, found, err := floors.ReadFloor(t.Context(), vault, recipe)
	if err != nil || !found || got != 0.25 {
		t.Fatalf("ReadFloor = %v, %v, %v; want 0.25, true, nil", got, found, err)
	}
	if _, found, err := floors.ReadFloor(t.Context(), domain.Vault{ID: "other"}, recipe); err != nil || found {
		t.Fatalf("ReadFloor of another vault = %v, %v; want false, nil", found, err)
	}
	if err := floors.DeleteFloor(t.Context(), vault, recipe); err != nil {
		t.Fatal(err)
	}
	if _, found, err := floors.ReadFloor(t.Context(), vault, recipe); err != nil || found {
		t.Fatal("the floor is still there after DeleteFloor, or the read failed")
	}
	if got, err := db.Vaults().SearchFloors().ListSmallChunkVectors(t.Context(), vault, recipe, 5); err != nil || len(got) != 0 {
		t.Fatalf("ListSmallChunkVectors = %v, %v; want none", got, err)
	}
}
