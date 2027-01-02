package note

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/frontmatter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestCacheNilReceiverGuards(t *testing.T) {
	var c *Cache
	v := domain.VaultID("v1")
	paths := []string{"a.md"}

	c.Invalidate()
	if c.getGeneration() != 0 || c.isVaultGraphLoaded(v) {
		t.Fatalf("nil cache generation/graph mismatch")
	}
	if err := c.ensureGraphLoaded(t.Context(), nil, v); err != nil {
		t.Fatalf("nil ensureGraphLoaded = %v", err)
	}
	if row, ok := c.getVaultRow(v); row != 0 || ok {
		t.Fatalf("nil vault row = %d, %v", row, ok)
	}
	if err := c.Close(); err != nil {
		t.Errorf("closing a nil cache returned %v", err)
	}
	c.setVaultRow(0, v, 1)

	if gen, cached, missing := c.splitLinksOf(v, paths); gen != 0 || len(cached) != 0 || !slices.Equal(missing, paths) {
		t.Fatalf("nil splitLinksOf = (%d, %v, %v)", gen, cached, missing)
	}
	c.setLinksOf(0, v, paths, nil)

	if gen, cached, missing := c.splitBacklinksOf(v, paths); gen != 0 || len(cached) != 0 || !slices.Equal(missing, paths) {
		t.Fatalf("nil splitBacklinksOf = (%d, %v, %v)", gen, cached, missing)
	}
	c.setBacklinksOf(0, v, paths, nil)

	dst := map[string][]string{}
	c.copyNamedInto(v, []string{"a"}, dst)
	c.setNamed(0, v, []string{"a"}, dst)

	if gen, cached, missing := c.splitNotes(v, paths); gen != 0 || len(cached) != 0 || !slices.Equal(missing, paths) {
		t.Fatalf("nil splitNotes = (%d, %v, %v)", gen, cached, missing)
	}
	c.setNotes(0, v, paths, nil)

	if gen, cached, missing := c.splitTypes(v, paths); gen != 0 || len(cached) != 0 || !slices.Equal(missing, paths) {
		t.Fatalf("nil splitTypes = (%d, %v, %v)", gen, cached, missing)
	}
	c.setTypes(0, v, paths, nil)

	if split, err := c.splitHeads(v, paths); err != nil || split.generation != 0 || len(split.cached) != 0 || !slices.Equal(split.missing, paths) {
		t.Fatalf("nil splitHeads = (%d, %v, %v, %v)", split.generation, split.cached, split.missing, err)
	}
	c.setHeads(0, v, paths, nil)
}

func TestCacheRejectsResultsFromAnEarlierGeneration(t *testing.T) {
	t.Parallel()
	cache := NewCache()
	vault := domain.VaultID("v1")
	paths := []string{"a.md"}
	before := cache.getGeneration()
	cache.Invalidate()
	current := cache.getGeneration()
	if current == before {
		t.Fatal("invalidation did not advance the generation")
	}
	cache.setVaultRow(current, vault, 7)
	cache.setVaultRow(before, vault, 99)
	cache.setNotes(before, vault, paths, map[string]domain.NoteRef{"a.md": {Title: "old"}})
	cache.setTypes(before, vault, paths, map[string]domain.NoteType{"a.md": "article"})
	cache.setHeads(before, vault, paths, map[string]frontmatter.Head{"a.md": {Type: "article"}})
	cache.setBacklinksOf(before, vault, paths, map[string][]domain.ResolvedLink{"a.md": {{From: "old.md"}}})
	cache.setNamed(before, vault, []string{"a"}, map[string][]string{"a": paths})
	setVaultGraph(cache, before, vault, 99, vaultGraph{})
	if row, found := cache.getVaultRow(vault); !found || row != 7 || cache.isVaultGraphLoaded(vault) {
		t.Errorf("row = %d, found = %v, graph loaded = %v", row, found, cache.isVaultGraphLoaded(vault))
	}
	if gen, notes, missing := cache.splitNotes(vault, paths); gen != current || len(notes) != 0 || !slices.Equal(missing, paths) {
		t.Errorf("notes: generation %d, result %v, missing %v", gen, notes, missing)
	}
	if gen, types, missing := cache.splitTypes(vault, paths); gen != current || len(types) != 0 || !slices.Equal(missing, paths) {
		t.Errorf("types: generation %d, result %v, missing %v", gen, types, missing)
	}
	if gen, links, missing := cache.splitBacklinksOf(vault, paths); gen != current || len(links) != 0 || !slices.Equal(missing, paths) {
		t.Errorf("backlinks: generation %d, result %v, missing %v", gen, links, missing)
	}
	if heads, err := cache.splitHeads(vault, paths); err != nil || heads.generation != current || len(heads.cached) != 0 || !slices.Equal(heads.missing, paths) {
		t.Errorf("heads = %+v, %v", heads, err)
	}
	named := map[string][]string{}
	cache.copyNamedInto(vault, []string{"a"}, named)
	if len(named) != 0 {
		t.Errorf("names from the earlier generation = %v", named)
	}
	if gen, notes, missing := cache.splitNotes("other", paths); gen != current || len(notes) != 0 || !slices.Equal(missing, paths) {
		t.Errorf("uncached vault notes = %d, %v, %v", gen, notes, missing)
	}
	if gen, types, missing := cache.splitTypes("other", paths); gen != current || len(types) != 0 || !slices.Equal(missing, paths) {
		t.Errorf("uncached vault types = %d, %v, %v", gen, types, missing)
	}
	if gen, links, missing := cache.splitLinksOf("other", paths); gen != current || links == nil || len(links) != 0 || !slices.Equal(missing, paths) {
		t.Errorf("uncached vault links = %d, %v, %v", gen, links, missing)
	}
}

func TestCacheStoresIndependentCopiesOfDecodedHeads(t *testing.T) {
	t.Parallel()
	cache := NewCache()
	vault := domain.VaultID("v1")
	heads := map[string]frontmatter.Head{"a.md": {Values: map[string]any{"score": 1}}}
	cache.setHeads(cache.getGeneration(), vault, []string{"a.md"}, heads)
	heads["a.md"].Values["score"] = 2
	got, err := cache.splitHeads(vault, []string{"a.md"})
	if err != nil || got.cached["a.md"].Values["score"] != 1 {
		t.Errorf("cached heads = %v, %v, want the original score", got.cached, err)
	}
}

func TestGraphCacheReusesTheVaultRowAndRetainsNamedCandidates(t *testing.T) {
	t.Parallel()
	cache := NewCache()
	vault := domain.VaultID("v1")
	gen := cache.getGeneration()
	cache.setVaultRow(gen, vault, 7)
	if row, found, err := getGraphVault(t.Context(), cache, nil, gen, vault); err != nil || !found || row != 7 {
		t.Errorf("cached vault = %d, %v, %v", row, found, err)
	}
	setVaultGraph(cache, gen, vault, 7, vaultGraph{named: map[string][]string{"alpha": {"Alpha.md"}}})
	if err := cache.ensureGraphLoaded(t.Context(), nil, vault); err != nil {
		t.Fatal(err)
	}
	resolver := cachedResolution{vaultID: vault, byFolded: map[string][]string{"alpha": {"Alpha.md"}}, named: map[string][]string{}}
	link := domain.ResolvedLink{Link: domain.Link{Target: domain.Address{Scheme: domain.SchemeName, Value: "alpha"}}}
	resolver.resolveLink("a.md", &link)
	if !slices.Equal(resolver.named["alpha"], []string{"Alpha.md"}) {
		t.Errorf("resolution retained %v, want Alpha.md", resolver.named)
	}
	names := map[string][]string{}
	cache.copyNamedInto(vault, []string{"alpha"}, names)
	if !slices.Equal(names["alpha"], []string{"Alpha.md"}) {
		t.Errorf("cached candidates = %v", names)
	}
}

func TestCachedCandidatesMergeExactAndExtensionPathsWithoutDuplicates(t *testing.T) {
	t.Parallel()
	const name = "notes/Alpha"
	folded := domain.NormalizeName(domain.LinkName(name))
	paths := map[string]string{name: folded, name + ".md": folded}
	for _, candidates := range [][]string{
		{"a/Alpha.md"}, {"a/Alpha.md", name}, {"a/Alpha.md", name + ".md"},
		{"a/Alpha.md", name, name + ".md"},
	} {
		original := slices.Clone(candidates)
		got := lookupCandidatesInMemory(name, paths, map[string][]string{folded: candidates})
		want := []string{"a/Alpha.md", name, name + ".md"}
		if !slices.Equal(got, want) || !slices.Equal(candidates, original) {
			t.Errorf("candidates = %v, original = %v, want %v and unchanged input", got, candidates, want)
		}
	}
	if got := lookupCandidatesInMemory(name, nil, nil); len(got) != 0 {
		t.Errorf("candidates without a matching path = %v", got)
	}
	if got := lookupCandidatesInMemory(name, map[string]string{name: folded}, nil); !slices.Equal(got, []string{name}) {
		t.Errorf("exact path only: %v", got)
	}
	if got := lookupCandidatesInMemory(name, map[string]string{name + ".md": folded}, nil); !slices.Equal(got, []string{name + ".md"}) {
		t.Errorf("extension path only: %v", got)
	}
}

func TestCachedBacklinksRequireMatchingIdentifiersOrFoldedNames(t *testing.T) {
	t.Parallel()
	for _, example := range []struct {
		target domain.Address
		id     string
		folded string
		want   bool
	}{
		{domain.Address{Scheme: domain.SchemeNote, Value: "a"}, "a", "other", true},
		{domain.Address{Scheme: domain.SchemeNote, Value: "a"}, "b", "alpha", false},
		{domain.Address{Scheme: domain.SchemeNote}, "", "alpha", false},
		{domain.Address{Scheme: domain.SchemeName, Value: "Alpha"}, "", "alpha", true},
		{domain.Address{Scheme: domain.SchemeName, Value: "Alpha"}, "", "other", false},
		{domain.Address{Scheme: "https", Value: "Alpha"}, "", "alpha", false},
	} {
		link := domain.ResolvedLink{Link: domain.Link{Target: example.target}}
		if got := isBacklinkMatch(link, "alpha", example.id, example.folded); got != example.want {
			t.Errorf("target = %v, id = %q, folded = %q, match = %v, want %v", example.target, example.id, example.folded, got, example.want)
		}
	}
}

func TestGraphLoaderReturnsErrorsForUnavailableTablesAndCanceledResolution(t *testing.T) {
	t.Parallel()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	cache := NewCache()
	if row, found, err := getGraphVault(t.Context(), cache, db, 0, "v1"); row != 0 || found || err == nil {
		t.Errorf("missing table: vault row = %d, found = %v, error = %v", row, found, err)
	}
	if err := cache.ensureGraphLoaded(t.Context(), db, "v1"); err == nil || cache.isVaultGraphLoaded("v1") {
		t.Errorf("graph load without a vault table returned %v", err)
	}
	cache.setVaultRow(cache.getGeneration(), "v1", 1)
	if err := cache.ensureGraphLoaded(t.Context(), db, "v1"); err == nil || cache.isVaultGraphLoaded("v1") {
		t.Errorf("graph load without note tables returned %v", err)
	}
	if _, err := loadVaultLinks(t.Context(), db, 1); err == nil {
		t.Error("link load without a links table succeeded")
	}
	if identified, err := loadIdentifiedNotes(t.Context(), db, nil); err != nil || identified == nil || len(identified) != 0 {
		t.Errorf("loadIdentifiedNotes with no identifiers = %v, %v", identified, err)
	}
	if _, err := loadIdentifiedNotes(t.Context(), db, []string{"a"}); err == nil {
		t.Error("identifier lookup without tables succeeded")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	resolver := vaultLinkResolver{}
	if _, err := resolver.resolve(ctx, []string{"a.md"}, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled link resolution returned %v", err)
	}
	if got, err := resolver.resolve(t.Context(), []string{"empty.md"}, nil); err != nil || len(got) != 0 {
		t.Errorf("empty link group = %v, %v", got, err)
	}
}

func TestCacheLearnsOnlyRegisteredVaultRows(t *testing.T) {
	t.Parallel()
	db := openReadFixture(t, "CREATE TABLE vaults (id INTEGER, identifier TEXT); INSERT INTO vaults VALUES (7, 'v1')")
	ctx := t.Context()
	cache := NewCache()
	if row, found, err := getGraphVault(ctx, cache, db, 0, "missing"); row != 0 || found || err != nil {
		t.Errorf("unknown vault: row = %d, found = %v, error = %v", row, found, err)
	}
	if err := cache.ensureGraphLoaded(ctx, db, "v1"); err == nil {
		t.Error("graph loaded without notes")
	}
	if row, ok := cache.getVaultRow("v1"); row != 7 || !ok {
		t.Errorf("cached row after graph failure = %d, %v", row, ok)
	}
	if _, ok := cache.getVaultRow("missing"); ok {
		t.Error("the unknown vault has a cached row")
	}
	cache.Invalidate()
	q := NewQueries(db).WithCache(cache)
	if _, err := q.GetNotes(ctx, "v1", []string{"a.md"}); err == nil {
		t.Error("notes loaded without a table")
	}
	if _, err := q.GetNotes(ctx, "missing", []string{"a.md"}); err != nil {
		t.Fatal(err)
	}
	if row, ok := cache.getVaultRow("v1"); row != 7 || !ok {
		t.Errorf("cached row after reference failure = %d, %v", row, ok)
	}
	if _, ok := cache.getVaultRow("missing"); ok {
		t.Error("reference lookup cached an unknown vault")
	}
	cache.Invalidate()
	if _, err := NewQueries(db).WithCache(cache).ListLinks(ctx, "v1", "a.md"); err == nil {
		t.Error("links loaded without a table")
	}
	if row, ok := cache.getVaultRow("v1"); row != 7 || !ok {
		t.Errorf("cached row after resolution failure = %d, %v", row, ok)
	}
}

func TestDataVersionChecksPreserveTheGenerationUntilTheConnectionChanges(t *testing.T) {
	t.Parallel()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	db.SetMaxOpenConns(1)
	cache := NewCache(WithDataVersion(db))
	testsupport.CloseAfter(t, cache)
	gen := cache.getGeneration()
	for range 2 {
		if err := syncCacheDataVersion(t.Context(), cache); err != nil {
			t.Fatal(err)
		}
		if cache.getGeneration() != gen {
			t.Error("an unchanged data version invalidated the cache")
		}
	}
	tracker, ok := cache.version.(*dataVersionTracker)
	if !ok || tracker.conn == nil {
		t.Fatal("data version checks did not pin a SQLite connection")
	}
	if err := tracker.conn.Close(); err != nil {
		t.Fatal(err)
	}
	if err := syncCacheDataVersion(t.Context(), cache); !errors.Is(err, sql.ErrConnDone) || cache.getGeneration() == gen {
		t.Errorf("closed connection returned %v, generation %d", err, cache.getGeneration())
	}
	gen = cache.getGeneration()
	if err := syncCacheDataVersion(t.Context(), cache); err != nil {
		t.Fatalf("retry with a new connection: %v", err)
	}
	if cache.getGeneration() != gen {
		t.Error("reconnecting after invalidation advanced the generation twice")
	}
	if err := cache.Close(); err != nil {
		t.Fatal(err)
	}
	if err := syncCacheDataVersion(t.Context(), cache); !errors.Is(err, sql.ErrConnDone) {
		t.Errorf("closed cache returned %v", err)
	}
}

func TestDataVersionChecksReturnCancellationAndConnectionErrors(t *testing.T) {
	t.Parallel()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	cache := NewCache(WithDataVersion(db))
	testsupport.CloseAfter(t, cache)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := cache.ensureGraphLoaded(ctx, nil, "v1"); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled graph load returned %v", err)
	}
	if err := cache.ensureGraphLoaded(t.Context(), nil, "v1"); err == nil {
		t.Error("a closed database supplied a data version")
	}
	paths := []string{"a.md"}
	q := NewQueries(nil).WithCache(cache)
	if _, err := q.GetNotes(ctx, "v1", paths); !errors.Is(err, context.Canceled) {
		t.Errorf("notes returned %v", err)
	}
	if _, err := q.GetTypes(ctx, "v1", paths); !errors.Is(err, context.Canceled) {
		t.Errorf("types returned %v", err)
	}
	if _, err := q.GetHeads(ctx, "v1", paths); !errors.Is(err, context.Canceled) {
		t.Errorf("heads returned %v", err)
	}
	if _, err := q.ListLinks(ctx, "v1", "a.md"); !errors.Is(err, context.Canceled) {
		t.Errorf("links returned %v", err)
	}
}

func TestCacheVaultRowLinksBacklinksAndNamed(t *testing.T) {
	c := NewCache()
	v := domain.VaultID("v1")
	gen := c.getGeneration()

	// Vault row missing until set, stale generation ignored, Invalidate clears.
	if _, ok := c.getVaultRow(v); ok {
		t.Fatalf("expected missing vault row")
	}
	c.setVaultRow(gen+1, v, 99)
	if _, ok := c.getVaultRow(v); ok {
		t.Fatalf("stale generation must not set vault row")
	}
	c.setVaultRow(gen, v, 42)
	if row, ok := c.getVaultRow(v); !ok || row != 42 {
		t.Fatalf("getVaultRow = (%d, %v), want (42, true)", row, ok)
	}

	// LinksOf: missing vault/paths, deduplication, cloning, empty slice omission, stale gen ignored.
	linkA := domain.ResolvedLink{From: "a.md", To: "b.md"}
	c.setLinksOf(gen+1, v, []string{"a.md"}, map[string][]domain.ResolvedLink{"a.md": {linkA}})
	_, cached, missing := c.splitLinksOf(v, []string{"a.md", "a.md", "b.md"})
	if len(cached) != 0 || !slices.Equal(missing, []string{"a.md", "b.md"}) {
		t.Fatalf("before setLinksOf = (%v, %v)", cached, missing)
	}
	c.setLinksOf(gen, v, []string{"a.md", "empty.md"}, map[string][]domain.ResolvedLink{"a.md": {linkA}})
	_, cached, missing = c.splitLinksOf(v, []string{"a.md", "empty.md", "miss.md", "miss.md"})
	if len(cached["a.md"]) != 1 || cached["a.md"][0].To != "b.md" || !slices.Equal(missing, []string{"miss.md"}) {
		t.Fatalf("after setLinksOf = (%v, %v)", cached, missing)
	}
	if _, hasEmpty := cached["empty.md"]; hasEmpty {
		t.Fatalf("empty links slice should be omitted from cached map")
	}
	// Mutating returned slice must not mutate cache.
	cached["a.md"][0].To = "mutated.md"
	_, again, _ := c.splitLinksOf(v, []string{"a.md"})
	if again["a.md"][0].To != "b.md" {
		t.Fatalf("cache slice was mutated: %+v", again["a.md"])
	}

	// BacklinksOf: same semantics.
	c.setBacklinksOf(gen+1, v, []string{"b.md"}, map[string][]domain.ResolvedLink{"b.md": {linkA}})
	c.setBacklinksOf(gen, v, []string{"b.md", "empty.md"}, map[string][]domain.ResolvedLink{"b.md": {linkA}})
	_, backCached, backMissing := c.splitBacklinksOf(v, []string{"b.md", "empty.md", "x.md", "x.md"})
	if len(backCached["b.md"]) != 1 || !slices.Equal(backMissing, []string{"x.md"}) {
		t.Fatalf("splitBacklinksOf = (%v, %v)", backCached, backMissing)
	}
	if _, hasEmpty := backCached["empty.md"]; hasEmpty {
		t.Fatalf("empty backlinks slice should be omitted")
	}

	// Named: copyNamedInto preserves existing dst entries and clones cached slices.
	c.setNamed(gen+1, v, []string{"foo"}, map[string][]string{"foo": {"wrong.md"}})
	c.setNamed(gen, v, []string{"foo", "bar"}, map[string][]string{"foo": {"foo.md"}, "bar": {"bar.md"}})
	dst := map[string][]string{"foo": {"keep.md"}}
	c.copyNamedInto(v, []string{"foo", "bar", "unknown"}, dst)
	if !slices.Equal(dst["foo"], []string{"keep.md"}) || !slices.Equal(dst["bar"], []string{"bar.md"}) {
		t.Fatalf("copyNamedInto dst = %v", dst)
	}
	if _, hasUnknown := dst["unknown"]; hasUnknown {
		t.Fatalf("unknown name should not be added")
	}

	// Invalidate increments generation and drops vault.
	c.Invalidate()
	if c.getGeneration() != gen+1 {
		t.Fatalf("generation after Invalidate = %d", c.getGeneration())
	}
	if _, ok := c.getVaultRow(v); ok {
		t.Fatalf("vault row should be cleared after Invalidate")
	}
}

func TestCacheNotesTypesHeadsAndGraphLoaded(t *testing.T) {
	c := NewCache()
	v := domain.VaultID("v1")
	gen := c.getGeneration()

	// Notes & Types: existing, negative cache (exists=false), deduplication, stale gen ignored.
	c.setNotes(gen+1, v, []string{"a.md"}, map[string]domain.NoteRef{"a.md": {Path: "a.md", Title: "Wrong"}})
	c.setNotes(gen, v, []string{"a.md", "absent.md"}, map[string]domain.NoteRef{"a.md": {Path: "a.md", Title: "A"}})
	_, notes, missNotes := c.splitNotes(v, []string{"a.md", "absent.md", "b.md", "b.md"})
	if notes["a.md"].Title != "A" || len(notes) != 1 || !slices.Equal(missNotes, []string{"b.md"}) {
		t.Fatalf("splitNotes = (%v, %v)", notes, missNotes)
	}

	c.setTypes(gen+1, v, []string{"a.md"}, map[string]domain.NoteType{"a.md": "wrong"})
	c.setTypes(gen, v, []string{"a.md", "absent.md"}, map[string]domain.NoteType{"a.md": "book"})
	_, types, missTypes := c.splitTypes(v, []string{"a.md", "absent.md", "b.md", "b.md"})
	if types["a.md"] != "book" || len(types) != 1 || !slices.Equal(missTypes, []string{"b.md"}) {
		t.Fatalf("splitTypes = (%v, %v)", types, missTypes)
	}

	// Heads: setHeads clones Values, splitHeads clones returned Values, negative cache omitted.
	c.setHeads(gen+1, v, []string{"a.md"}, map[string]frontmatter.Head{"a.md": {Type: "bad"}})
	c.setHeads(gen, v, []string{"a.md", "absent.md"}, map[string]frontmatter.Head{
		"a.md": {Type: "book", Values: map[string]any{"k": "v"}},
	})
	headsSplit, err := c.splitHeads(v, []string{"a.md", "absent.md", "c.md", "c.md"})
	heads, missHeads := headsSplit.cached, headsSplit.missing
	if err != nil || heads["a.md"].Values["k"] != "v" || len(heads) != 1 || !slices.Equal(missHeads, []string{"c.md"}) {
		t.Fatalf("splitHeads = (%v, %v, %v)", heads, missHeads, err)
	}
	heads["a.md"].Values["k"] = "mutated"
	again, err := c.splitHeads(v, []string{"a.md"})
	heads2 := again.cached
	if err != nil || heads2["a.md"].Values["k"] != "v" {
		t.Fatalf("cached head Values was mutated: %+v", heads2["a.md"])
	}

	// When isGraphLoaded=true, splitLinksOf/splitBacklinksOf/splitNotes/splitTypes have 0 missing,
	// and splitHeads decodes rawFrontmatter for known types.
	c.mu.Lock()
	vc := c.getOrCreateVault(v)
	vc.isGraphLoaded = true
	vc.types["loaded.md"] = cachedNoteType{noteType: "article", exists: true}
	vc.types["bad.md"] = cachedNoteType{noteType: "article", exists: true}
	vc.rawFrontmatter = map[string]sql.NullString{
		"loaded.md": {String: `{"score": 10}`, Valid: true},
		"bad.md":    {String: `{invalid`, Valid: true},
	}
	c.mu.Unlock()

	if !c.isVaultGraphLoaded(v) {
		t.Fatalf("expected isVaultGraphLoaded=true")
	}
	if _, _, m := c.splitLinksOf(v, []string{"never-seen.md"}); len(m) != 0 {
		t.Fatalf("graph-loaded splitLinksOf missing = %v", m)
	}
	if _, _, m := c.splitBacklinksOf(v, []string{"never-seen.md"}); len(m) != 0 {
		t.Fatalf("graph-loaded splitBacklinksOf missing = %v", m)
	}
	if _, _, m := c.splitNotes(v, []string{"never-seen.md"}); len(m) != 0 {
		t.Fatalf("graph-loaded splitNotes missing = %v", m)
	}
	if _, _, m := c.splitTypes(v, []string{"never-seen.md"}); len(m) != 0 {
		t.Fatalf("graph-loaded splitTypes missing = %v", m)
	}

	decodedSplit, err := c.splitHeads(v, []string{"loaded.md", "unknown.md"})
	decoded, missDecoded := decodedSplit.cached, decodedSplit.missing
	if err != nil || len(missDecoded) != 0 || decoded["loaded.md"].Type != "article" {
		t.Fatalf("graph-loaded splitHeads = (%+v, %v, %v)", decoded, missDecoded, err)
	}
	if _, ok := decoded["unknown.md"]; ok {
		t.Fatalf("unknown path should not be decoded")
	}
	decoded["loaded.md"].Values["score"] = 20
	got, err := c.splitHeads(v, []string{"loaded.md"})
	if err != nil || got.cached["loaded.md"].Values["score"] != 10 {
		t.Errorf("cached score after editing the answer = %v, %v", got.cached, err)
	}

	// Invalid raw frontmatter returns error naming the path.
	if _, err := c.splitHeads(v, []string{"bad.md"}); !errors.As(err, new(*json.SyntaxError)) || !strings.Contains(err.Error(), "bad.md") {
		t.Fatalf("expected error mentioning bad.md, got %v", err)
	}
	if _, exists := vc.heads["loaded.md"]; !exists {
		t.Error("decoded frontmatter was not retained")
	}
}
