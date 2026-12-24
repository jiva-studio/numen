package chunk_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestPluginSourcesShareVectorsUntilTheLastSourceIsRemoved(t *testing.T) {
	s := newStore(t)
	repo := s.db.Chunks().Repository()
	ctx := t.Context()
	kind := string(domain.KindPlugin)
	name := chunk.Source{Path: ".numen/example.plugin/group/name", Kind: kind}
	first := chunk.Source{Path: ".numen/example.plugin/group/first", Kind: kind}
	second := chunk.Source{Path: ".numen/example.plugin/other/second", Kind: kind}
	for _, title := range []string{"Old title", "New title"} {
		if err := repo.SaveName(ctx, repoVaultA, name, title); err != nil {
			t.Fatal(err)
		}
	}
	if got := s.strings("SELECT text FROM titles_fts"); len(got) != 1 || got[0] != "New title" {
		t.Fatalf("indexed titles %v", got)
	}
	for _, source := range []chunk.Source{first, second} {
		if err := repo.SaveExtraction(ctx, repoVaultA, source, []chunk.Chunk{{Text: "shared", Length: 6}}); err != nil {
			t.Fatal(err)
		}
	}
	vectors := make([]chunk.Vector, 0, 2)
	for _, source := range []chunk.Source{first, second} {
		value := s.vectorFor(s.rowsOf(repoVaultA, source.Path)[0], "model", 1)
		value.Path = source.Path
		vectors = append(vectors, value)
	}
	if err := repo.SaveVectors(ctx, vectors); err != nil {
		t.Fatal(err)
	}
	if err := repo.RemoveSources(ctx, repoVaultA, kind, []string{name.Path, first.Path}); err != nil {
		t.Fatal(err)
	}
	if s.count("SELECT count(*) FROM titles_fts") != 0 || s.count("SELECT count(*) FROM chunks_fts") != 1 {
		t.Fatal("the name and only the removed source's text must disappear")
	}
	if s.count("SELECT count(*) FROM vectors") != 1 || s.count("SELECT count(*) FROM chunks_vec") != 1 {
		t.Fatal("the remaining source needs its vector")
	}
	if err := repo.RemoveSources(ctx, repoVaultA, kind, []string{second.Path}); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveVectors(ctx, vectors); err != nil {
		t.Fatal(err)
	}
	if s.count("SELECT count(*) FROM vectors") != 0 || s.count("SELECT count(*) FROM chunks_vec") != 0 {
		t.Fatal("a delayed result restored a deleted vector")
	}
}
