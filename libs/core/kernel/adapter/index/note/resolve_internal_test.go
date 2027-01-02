package note

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestCandidateNames_OmitDuplicatesAndResolvedNames(t *testing.T) {
	links := []domain.ResolvedLink{
		{Link: domain.Link{Target: domain.Address{Scheme: domain.SchemeNote, Value: "id1"}}},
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
	if !slices.Equal(cands.paths, []string{"Alpha", "Alpha.md", "sub/Alpha", "sub/Alpha.md"}) {
		t.Errorf("candidate paths = %v", cands.paths)
	}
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
	appendCandidatePath("sub/Alpha", folded, cands, outNamed)
	if !slices.Equal(outNamed["sub/Alpha"], []string{"Alpha.md", "dir/Alpha.md", "sub/Alpha"}) {
		t.Errorf("exact path candidates = %v", outNamed["sub/Alpha"])
	}
}

func TestResolutionPreloadsOnlyMissingIdentifiersAndNames(t *testing.T) {
	t.Parallel()
	db := openReadFixture(t, `
		CREATE TABLE vaults (id INTEGER, identifier TEXT);
		CREATE TABLE sources (id INTEGER, vault_id INTEGER, path TEXT);
		CREATE TABLE notes (source_id INTEGER, vault_id INTEGER, folded_name TEXT, identifier TEXT);
		INSERT INTO vaults VALUES (1, 'v1');
		INSERT INTO sources VALUES (1, 1, 'a.md'), (2, 1, 'b.md');
		INSERT INTO notes VALUES (1, 1, 'a', 'id-a'), (2, 1, 'b', 'id-b')`)
	ctx := t.Context()
	statements := newStatementCache(db)
	t.Cleanup(func() {
		if err := statements.close(); err != nil {
			t.Error(err)
		}
	})
	cache := NewCache()
	r := resolution{
		statements: statements, vault: 1, vaultID: "v1", cache: cache,
		named:      map[string][]string{},
		identified: map[string]identifiedNote{"id-a": {vault: "v1", path: "cached.md"}},
	}
	links := []domain.ResolvedLink{
		{Link: domain.Link{Target: domain.Address{Scheme: domain.SchemeName, Value: "a"}}},
		{Link: domain.Link{Target: domain.Address{Scheme: domain.SchemeNote, Value: "id-a"}}},
		{Link: domain.Link{Target: domain.Address{Scheme: domain.SchemeNote, Value: "id-b"}}},
		{Link: domain.Link{Target: domain.Address{Scheme: domain.SchemeName, Value: "b"}}},
	}
	if err := r.preloadCandidates(ctx, links); err != nil {
		t.Fatal(err)
	}
	if r.identified["id-a"].path != "cached.md" || r.identified["id-b"].path != "b.md" {
		t.Errorf("identified = %v", r.identified)
	}
	named := map[string][]string{}
	cache.copyNamedInto("v1", []string{"a", "b"}, named)
	if !slices.Equal(named["a"], []string{"a.md"}) || !slices.Equal(named["b"], []string{"b.md"}) {
		t.Errorf("cached candidates = %v", named)
	}
	r.named = map[string][]string{}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := r.preloadCandidates(ctx, links); err != nil {
		t.Errorf("repeat lookup with a closed database returned %v", err)
	}
}

func TestBatchedResolutionReportsMissingTablesAndCanceledReads(t *testing.T) {
	t.Parallel()
	db := openReadFixture(t, `
		CREATE TABLE vaults (id INTEGER, identifier TEXT);
		CREATE TABLE sources (id INTEGER, vault_id INTEGER, path TEXT, kind TEXT);
		CREATE TABLE notes (source_id INTEGER, vault_id INTEGER, folded_name TEXT, identifier TEXT, title TEXT, type TEXT, frontmatter TEXT);
		INSERT INTO vaults VALUES (1, 'v1');
		INSERT INTO sources VALUES (1, 1, 'a.md', 'note'), (2, 1, 'b.md', 'note');
		INSERT INTO notes VALUES (1, 1, 'a', 'id-a', 'A', 'note', NULL), (2, 1, 'a', 'id-a', 'B', 'note', NULL)`)
	ctx := t.Context()
	statements := newStatementCache(db)
	t.Cleanup(func() {
		if err := statements.close(); err != nil {
			t.Error(err)
		}
	})
	r := resolution{statements: statements, vault: 1, vaultID: "v1", named: map[string][]string{}, identified: map[string]identifiedNote{}}
	paths := []string{"a.md", "b.md"}
	addresses, err := r.readAddressingAt(ctx, paths)
	if err != nil || !slices.Equal(addresses.identifiers, []string{"id-a"}) || !slices.Equal(addresses.bases, []string{"a"}) {
		t.Errorf("addresses = %v, %v, want one identifier and one name", addresses, err)
	}
	if _, err := r.getBacklinksOf(ctx, paths); err == nil {
		t.Error("backlinks returned no error without the links table")
	}
	if _, err := r.getLinks(ctx, "a.md"); err == nil {
		t.Error("links returned no error without the links table")
	}
	if _, err := r.getBacklinks(ctx, "a.md"); err == nil {
		t.Error("single backlinks returned no error without the links table")
	}
	if _, err := loadVaultGraph(ctx, db, 1, "v1"); err == nil {
		t.Error("graph loaded without the links table")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := r.resolveLinksOf(canceled, nil, paths); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled resolution returned %v", err)
	}
	if got, err := r.resolveLinksOf(ctx, nil, paths); err != nil || len(got) != 0 {
		t.Errorf("empty link groups = %v, %v", got, err)
	}
}
