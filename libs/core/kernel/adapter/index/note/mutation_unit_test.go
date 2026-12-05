package note

import (
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/frontmatter"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

/* -------------------------------- cache.go -------------------------------- */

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
	if _, ok := c.getVaultRow(v); ok {
		t.Fatalf("nil getVaultRow should be false")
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

	// Invalid raw frontmatter returns error naming the path.
	if _, err := c.splitHeads(v, []string{"bad.md"}); err == nil || !strings.Contains(err.Error(), "bad.md") {
		t.Fatalf("expected error mentioning bad.md, got %v", err)
	}
}

/* ----------------------- resolve.go & frontmatter.go ---------------------- */

func TestResolveCandidateHelpersAndFrontmatter(t *testing.T) {
	links := []domain.ResolvedLink{
		{Link: domain.Link{Target: domain.Address{Scheme: domain.SchemeNote, Value: "id1"}}},
		{Link: domain.Link{Target: domain.Address{Scheme: domain.SchemeName, Value: "Alpha"}}},
		{Link: domain.Link{Target: domain.Address{Scheme: domain.SchemeName, Value: "Alpha"}}},
		{Link: domain.Link{Target: domain.Address{Scheme: domain.SchemeName, Value: "Beta"}}},
	}
	named := map[string][]string{"Beta": {"beta.md"}}
	requested := getRequestedNames(links, named)
	if !slices.Equal(requested, []string{"Alpha"}) {
		t.Fatalf("getRequestedNames = %v", requested)
	}
	if missing := getMissingNames([]string{"Alpha", "Beta"}, named); !slices.Equal(missing, []string{"Alpha"}) {
		t.Fatalf("getMissingNames = %v", missing)
	}

	// createCandidateNames & appendCandidatePath avoid duplicating exact path matches via base match.
	outNamed := map[string][]string{}
	cands := createCandidateNames([]string{"Alpha", "sub/Alpha"}, outNamed)
	if len(cands.bases) != 1 {
		t.Fatalf("expected deduplicated folded base, got %v", cands.bases)
	}
	folded := domain.NormalizeName(domain.LinkName("Alpha"))
	appendCandidatePath("Alpha.md", folded, cands, outNamed)
	appendCandidatePath("dir/Alpha.md", folded, cands, outNamed)
	if !slices.Equal(outNamed["Alpha"], []string{"Alpha.md", "dir/Alpha.md"}) {
		t.Fatalf("outNamed[Alpha] = %v", outNamed["Alpha"])
	}
	if !slices.Equal(outNamed["sub/Alpha"], []string{"Alpha.md", "dir/Alpha.md"}) {
		t.Fatalf("outNamed[sub/Alpha] = %v", outNamed["sub/Alpha"])
	}

	// readValues: invalid NullString, invalid JSON, full map with json.Number, and key filtering.
	vals, err := readValues(sql.NullString{Valid: false}, nil)
	if err != nil || len(vals) != 0 {
		t.Fatalf("null readValues = (%v, %v)", vals, err)
	}
	if _, err := readValues(sql.NullString{String: `{bad`, Valid: true}, nil); err == nil {
		t.Fatalf("expected invalid JSON error")
	}
	vals, err = readValues(sql.NullString{String: `{"a":1,"b":"two"}`, Valid: true}, nil)
	if err != nil || len(vals) != 2 {
		t.Fatalf("all readValues = (%v, %v)", vals, err)
	}
	if _, isNum := vals["a"].(json.Number); !isNum {
		t.Fatalf("expected json.Number, got %T", vals["a"])
	}
	filtered, err := readValues(sql.NullString{String: `{"a":1,"b":"two"}`, Valid: true}, []string{"b", "missing"})
	if err != nil || len(filtered) != 1 || filtered["b"] != "two" {
		t.Fatalf("filtered readValues = (%v, %v)", filtered, err)
	}

	// FrontmatterChanges: nil/empty no-op, vault filtering, cloning, unsubscribe.
	var nilChanges *FrontmatterChanges
	nilChanges.publish("v1", []string{"a.md"})

	fc := &FrontmatterChanges{}
	var gotV1 [][]string
	var gotV2 [][]string
	stopV1 := fc.Watch("v1", func(paths []string) {
		gotV1 = append(gotV1, paths)
		paths[0] = "mutated"
	})
	_ = fc.Watch("v2", func(paths []string) {
		gotV2 = append(gotV2, paths)
	})
	fc.publish("v1", nil)
	srcPaths := []string{"a.md"}
	fc.publish("v1", srcPaths)
	if len(gotV1) != 1 || len(gotV2) != 0 || srcPaths[0] != "a.md" {
		t.Fatalf("publish v1: gotV1=%v gotV2=%v src=%v", gotV1, gotV2, srcPaths)
	}
	stopV1()
	fc.publish("v1", []string{"b.md"})
	if len(gotV1) != 1 {
		t.Fatalf("unsubscribed watcher must not fire: %v", gotV1)
	}
}
