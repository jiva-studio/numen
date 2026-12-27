package chunk_test

import (
	"fmt"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
	sourcedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestPluginSourcesShareVectorsUntilTheLastSourceIsRemoved(t *testing.T) {
	t.Parallel()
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

func TestPluginSearchFiltersBeforeLimiting(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	ctx := t.Context()
	repo := s.db.Chunks().Repository()
	const prefix = "/plugin/example/records/"
	const current = prefix + "current/"
	for _, path := range []string{current + "one", prefix + "older/two", "/plugin/other/records/other/three"} {
		src := chunk.Source{Path: path, Kind: string(domain.KindPlugin)}
		if err := repo.SaveExtraction(ctx, repoVaultA, src, []chunk.Chunk{{Text: "wolf", Length: 4}}); err != nil {
			t.Fatal(err)
		}
	}
	q := s.db.Chunks().Search()
	hits, err := q.FindLexical(ctx, repoVaultA, sourcedomain.LexicalQuery{Text: "wolf", Kinds: []domain.SourceKind{domain.KindPlugin}, PluginPrefix: prefix, ExcludePrefix: current, Limit: 1})
	if err != nil || len(hits) != 1 || hits[0].Path != prefix+"older/two" {
		t.Fatalf("scoped matches: %v, %v", hits, err)
	}
	hits, err = q.FindLexical(ctx, repoVaultA, sourcedomain.LexicalQuery{Text: "wolf", Limit: 10})
	if err != nil || len(hits) != 0 {
		t.Fatalf("default matches: %v, %v", hits, err)
	}
	name := chunk.Source{Path: prefix + "older/older", Kind: string(domain.KindPlugin)}
	if err := repo.SaveName(ctx, repoVaultA, name, "Wolf notes"); err != nil {
		t.Fatal(err)
	}
	query := sourcedomain.LexicalQuery{Text: "wolf", Limit: 1, Kinds: []domain.SourceKind{domain.KindPlugin}, PluginPrefix: prefix, ExcludePrefix: current}
	names, err := s.db.Notes().Queries().GetScopedNameMatches(ctx, repoVaultA, query)
	if err != nil || len(names) != 1 || names[0].Path != name.Path {
		t.Fatalf("scoped names: %v, %v", names, err)
	}
	if err := repo.RemoveSources(ctx, repoVaultA, string(domain.KindPlugin), []string{name.Path}); err != nil {
		t.Fatal(err)
	}
	names, err = s.db.Notes().Queries().GetScopedNameMatches(ctx, repoVaultA, query)
	if err != nil || len(names) != 0 {
		t.Fatalf("deleted names: %v, %v", names, err)
	}
}

func TestPluginVectorSearchExcludesTheCurrentGroupBeforeTheLimit(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	ctx := t.Context()
	repo := s.db.Chunks().Repository()
	const prefix = "/plugin/example/records/"
	const current = prefix + "current/"
	const previous = prefix + "previous/one"
	var vectors []chunk.Vector
	for _, path := range []string{current + "one", "/plugin/other/records/one/two", previous} {
		src := chunk.Source{Path: path, Kind: string(domain.KindPlugin)}
		if err := repo.SaveExtraction(ctx, repoVaultA, src, []chunk.Chunk{{Text: path, Length: len(path)}}); err != nil {
			t.Fatal(err)
		}
		value := s.vectorFor(s.rowsOf(repoVaultA, path)[0], recipe, 0xFF)
		value.Path = path
		vectors = append(vectors, value)
	}
	if err := repo.SaveVectors(ctx, vectors); err != nil {
		t.Fatal(err)
	}
	q := s.db.Chunks().Search()
	ids, err := q.FindCoarseCandidates(ctx, repoVaultA, sourcedomain.CoarseQuery{
		Recipe: recipe, Vector: seedVector(0xFF), Kinds: []domain.SourceKind{domain.KindPlugin},
		PluginPrefix: prefix, ExcludePrefix: current, Limit: 1,
	})
	if err != nil || len(ids) != 1 || ids[0] != chunk.FormatID(vectors[2].Chunk) {
		t.Fatalf("candidates %v, error %v", ids, err)
	}
}

func TestPluginCandidatesKeepAnotherGroupWhenOneFillsBothRankings(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	ctx := t.Context()
	repo := s.db.Chunks().Repository()
	const prefix = "/plugin/example/records/"
	const other = prefix + "other/one"
	kinds := []domain.SourceKind{domain.KindPlugin}
	var vectors []chunk.Vector
	for i := range 20 {
		path := fmt.Sprintf("%slong/%d", prefix, i)
		text := "wolf wolf"
		if i == 19 {
			path = other
			text = "wolf"
		}
		src := chunk.Source{Path: path, Kind: string(domain.KindPlugin)}
		if err := repo.SaveExtraction(ctx, repoVaultA, src, []chunk.Chunk{{Text: text, Length: len(text)}}); err != nil {
			t.Fatal(err)
		}
		value := s.vectorFor(s.rowsOf(repoVaultA, path)[0], recipe, 0xFF)
		value.Path = path
		vectors = append(vectors, value)
	}
	if err := repo.SaveVectors(ctx, vectors); err != nil {
		t.Fatal(err)
	}
	q := queriesOf(s.db)
	words, err := q.FindLexical(ctx, repoVaultA, sourcedomain.LexicalQuery{Text: "wolf", Kinds: kinds, PluginPrefix: prefix, Limit: 2})
	if err != nil || len(words) != 2 || words[1].Path != other {
		t.Fatalf("word candidates %v, error %v", words, err)
	}
	nearest, err := q.FindNearest(ctx, repoVaultA, sourcedomain.NearestQuery{
		Recipe: recipe, Vector: seedVector(0xFF), Kinds: kinds, PluginPrefix: prefix, Limit: 2, Floor: -1,
	})
	if err != nil || len(nearest) != 2 || nearest[1].Path != other {
		t.Fatalf("vector candidates %v, error %v", nearest, err)
	}
}

func TestMixedCandidatesKeepAPluginGroupWhenOneFileFillsBothRankings(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	ctx := t.Context()
	repo := s.db.Chunks().Repository()
	const book = "library/Wolves.pdf"
	const message = "/plugin/example/records/pack/one"
	kinds := []domain.SourceKind{domain.KindNote, domain.KindFile, domain.KindPlugin}
	passages := make([]chunk.Chunk, 20)
	for i := range passages {
		text := fmt.Sprintf("wolf wolf %d", i)
		passages[i] = chunk.Chunk{Start: i * 20, Text: text, Length: len(text)}
	}
	var vectors []chunk.Vector
	for _, source := range []struct {
		path   string
		kind   domain.SourceKind
		chunks []chunk.Chunk
	}{
		{book, domain.KindFile, passages},
		{message, domain.KindPlugin, []chunk.Chunk{{Text: "one wolf in a longer message", Length: 28}}},
	} {
		src := chunk.Source{Path: source.path, Kind: string(source.kind)}
		if err := repo.SaveExtraction(ctx, repoVaultA, src, source.chunks); err != nil {
			t.Fatal(err)
		}
		for _, row := range s.rowsOf(repoVaultA, source.path) {
			value := s.vectorFor(row, recipe, 0xFF)
			value.Path = source.path
			vectors = append(vectors, value)
		}
	}
	if err := repo.SaveVectors(ctx, vectors); err != nil {
		t.Fatal(err)
	}
	q := queriesOf(s.db)
	words, err := q.FindLexical(ctx, repoVaultA, sourcedomain.LexicalQuery{Text: "wolf", Kinds: kinds, PluginPrefix: "/plugin/example/records/", Limit: 3})
	if err != nil || len(words) != 3 || words[0].Path != book || words[2].Path != message {
		t.Fatalf("word candidates %v, error %v", words, err)
	}
	nearest, err := q.FindNearest(ctx, repoVaultA, sourcedomain.NearestQuery{
		Recipe: recipe, Vector: seedVector(0xFF), Kinds: kinds, PluginPrefix: "/plugin/example/records/", Limit: 3, Floor: -1,
	})
	if err != nil || len(nearest) != 3 || nearest[0].Path != book || nearest[2].Path != message {
		t.Fatalf("vector candidates %v, error %v", nearest, err)
	}
}

func TestDefaultVectorSearchExcludesPluginSourcesBeforeTheLimit(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	ctx := t.Context()
	repo := s.db.Chunks().Repository()
	const note = "notes/heron.md"
	sources := []chunk.Source{{Path: note, Kind: string(domain.KindNote)}}
	for i := range 20 {
		sources = append(sources, chunk.Source{Path: fmt.Sprintf("/plugin/example/records/group/%d", i), Kind: string(domain.KindPlugin)})
	}
	var vectors []chunk.Vector
	for _, src := range sources {
		if err := repo.SaveExtraction(ctx, repoVaultA, src, []chunk.Chunk{{Text: "heron", Length: 5}}); err != nil {
			t.Fatal(err)
		}
		seed := byte(0xFF)
		if src.Path == note {
			seed = 0xFE
		}
		value := s.vectorFor(s.rowsOf(repoVaultA, src.Path)[0], recipe, seed)
		value.Path = src.Path
		vectors = append(vectors, value)
	}
	if err := repo.SaveVectors(ctx, vectors); err != nil {
		t.Fatal(err)
	}
	nearest, err := queriesOf(s.db).FindNearest(ctx, repoVaultA, sourcedomain.NearestQuery{
		Recipe: recipe, Vector: seedVector(0xFF), Limit: 1, Floor: -1,
	})
	if err != nil || len(nearest) != 1 || nearest[0].Path != note {
		t.Fatalf("nearest %v, error %v, want %s", nearest, err, note)
	}
}

func TestASearchIncludingPluginSourcesRanksFilesAsASearchOfFilesDoes(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	ctx := t.Context()
	repo := s.db.Chunks().Repository()
	const book, note = "library/Wolves.pdf", "notes/wolf.md"
	passages := make([]chunk.Chunk, 20)
	for i := range passages {
		text := fmt.Sprintf("wolf wolf %d", i)
		passages[i] = chunk.Chunk{Start: i * 20, Text: text, Length: len(text)}
	}
	var vectors []chunk.Vector
	for _, source := range []struct {
		path   string
		kind   domain.SourceKind
		seed   byte
		chunks []chunk.Chunk
	}{
		{book, domain.KindFile, 0xFF, passages},
		{note, domain.KindNote, 0xFE, []chunk.Chunk{{Text: "one wolf in a much longer note about dogs", Length: 41}}},
	} {
		src := chunk.Source{Path: source.path, Kind: string(source.kind)}
		if err := repo.SaveExtraction(ctx, repoVaultA, src, source.chunks); err != nil {
			t.Fatal(err)
		}
		for _, row := range s.rowsOf(repoVaultA, source.path) {
			value := s.vectorFor(row, recipe, source.seed)
			value.Path = source.path
			vectors = append(vectors, value)
		}
	}
	if err := repo.SaveVectors(ctx, vectors); err != nil {
		t.Fatal(err)
	}
	q := queriesOf(s.db)
	for name, kinds := range map[string][]domain.SourceKind{
		"files": nil, "files and plugins": {domain.KindNote, domain.KindFile, domain.KindPlugin},
	} {
		words, err := q.FindLexical(ctx, repoVaultA, sourcedomain.LexicalQuery{Text: "wolf", Kinds: kinds, Limit: 2})
		if err != nil || len(words) != 2 || words[0].Path != book || words[1].Path != book {
			t.Errorf("%s by words: %v, %v", name, words, err)
		}
		nearest, err := q.FindNearest(ctx, repoVaultA, sourcedomain.NearestQuery{
			Recipe: recipe, Vector: seedVector(0xFF), Kinds: kinds, Limit: 2, Floor: -1,
		})
		if err != nil || len(nearest) != 2 || nearest[1].ChunkID == chunk.FormatID(s.rowsOf(repoVaultA, note)[0]) {
			t.Errorf("%s by meaning: %v, %v", name, nearest, err)
		}
	}
}
