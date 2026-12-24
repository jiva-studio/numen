package chunk

import (
	"database/sql"
	"errors"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"math"
	"os"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

func openCollectionIndex(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	testsupport.CloseAfter(t, db)
	schema, err := os.ReadFile("../migration/0011_plugin_collections.sql")
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile("testdata/collection.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), string(fixture)+"\n"+string(schema)); err != nil {
		t.Fatal(err)
	}
	setCollectionScope(t, db)
	return db
}

func setCollectionScope(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), `
		INSERT INTO vaults VALUES (1,'one'), (2,'two');
		INSERT INTO plugin_collections VALUES
			(1,'owner','history',1,1), (2,'owner','history',1,1),
			(1,'other','history',1,1), (1,'owner','private',1,1);
	`); err != nil {
		t.Fatal(err)
	}
}

func getCollectionScope() plugin.CollectionScope {
	return plugin.CollectionScope{VaultID: "one", PluginID: "owner", Collection: "history", Generation: 1}
}

func publishPassage(t *testing.T, db *sql.DB, scope plugin.CollectionScope, id, text string) {
	t.Helper()
	source := CollectionSource{ID: id, Kind: "article", Revision: 1, Passages: []CollectionPassage{
		{Selector: "reply", GroupID: "group", Text: text},
	}}
	if err := replaceCollectionSource(t.Context(), db, scope, source); err != nil {
		t.Fatal(err)
	}
}

func findPassages(t *testing.T, db *sql.DB, query plugin.CollectionQuery) []plugin.CollectionHit {
	t.Helper()
	hits, err := NewSearch(db).findCollectionPassages(t.Context(), query)
	if err != nil {
		t.Fatal(err)
	}
	return hits
}

func TestCollectionScopePrecedesTheCandidateLimit(t *testing.T) {
	db := openCollectionIndex(t)
	scope := getCollectionScope()
	publishPassage(t, db, scope, "old", "wolves in the forest")
	publishPassage(t, db, scope, "active", "wolves wolves wolves")
	for _, other := range []plugin.CollectionScope{
		{VaultID: "two", PluginID: "owner", Collection: "history", Generation: 1},
		{VaultID: "one", PluginID: "other", Collection: "history", Generation: 1},
		{VaultID: "one", PluginID: "owner", Collection: "private", Generation: 1},
	} {
		publishPassage(t, db, other, "hidden", "wolves wolves wolves wolves")
	}
	query := plugin.CollectionQuery{Scope: scope, Kind: "article", Text: "wolves", Each: 1, Limit: 1}
	if hits := findPassages(t, db, query); len(hits) != 1 || hits[0].SourceID != "active" {
		t.Fatalf("unfiltered: %+v", hits)
	}
	query.ExcludeID = "active"
	if hits := findPassages(t, db, query); len(hits) != 1 || hits[0].SourceID != "old" {
		t.Fatalf("excluded: %+v", hits)
	}
}

func TestCollectionLimitsBySourceAndKeepsSelectors(t *testing.T) {
	db := openCollectionIndex(t)
	scope := getCollectionScope()
	source := CollectionSource{ID: "old", Revision: 1, Kind: "article", Passages: []CollectionPassage{
		{Selector: "a", GroupID: "group", Text: "wolves"},
		{Selector: "b", GroupID: "group", Text: "wolves"},
	}}
	if err := replaceCollectionSource(t.Context(), db, scope, source); err != nil {
		t.Fatal(err)
	}
	query := plugin.CollectionQuery{Scope: scope, Kind: "article", Text: "wolves", Each: 1, Limit: 2}
	if hits := findPassages(t, db, query); len(hits) != 1 {
		t.Fatalf("one per source: %+v", hits)
	}
	query.Each = 2
	hits := findPassages(t, db, query)
	if len(hits) != 2 || hits[0].Selector != "a" || hits[1].Selector != "b" {
		t.Fatalf("two selectors: %+v", hits)
	}
}

func TestCollectionRejectsAnExpiredGrant(t *testing.T) {
	db := openCollectionIndex(t)
	scope := getCollectionScope()
	publishPassage(t, db, scope, "old", "wolves")
	if _, err := db.ExecContext(t.Context(), "UPDATE plugin_collections SET generation = 2, enabled = 0"); err != nil {
		t.Fatal(err)
	}
	query := plugin.CollectionQuery{Scope: scope, Kind: "article", Text: "wolves", Each: 1, Limit: 1}
	if hits := findPassages(t, db, query); len(hits) != 0 {
		t.Fatalf("expired grant: %+v", hits)
	}
	if err := replaceCollectionSource(t.Context(), db, scope, CollectionSource{ID: "old", Kind: "article", Revision: 2}); !errors.Is(err, plugin.ErrCollectionChanged) {
		t.Fatalf("expired write: %v", err)
	}
	if _, err := db.ExecContext(t.Context(), "UPDATE plugin_collections SET enabled = 1"); err != nil {
		t.Fatal(err)
	}
	query.Scope.Generation = 2
	if hits := findPassages(t, db, query); len(hits) != 0 {
		t.Fatalf("previous Generation: %+v", hits)
	}
}

func TestCollectionReplacementRollsBackAndRemovalKeepsRevision(t *testing.T) {
	db := openCollectionIndex(t)
	scope := getCollectionScope()
	publishPassage(t, db, scope, "old", "wolves")
	publishPassage(t, db, scope, "old", "wolves")
	passage := CollectionPassage{Selector: "reply", GroupID: "group", Text: "bears"}
	source := CollectionSource{ID: "old", Revision: 2, Kind: "article", Passages: []CollectionPassage{passage, passage}}
	if err := replaceCollectionSource(t.Context(), db, scope, source); err == nil {
		t.Fatal("duplicate passage accepted")
	}
	query := plugin.CollectionQuery{Scope: scope, Kind: "article", Text: "wolves", Each: 1, Limit: 1}
	if hits := findPassages(t, db, query); len(hits) != 1 || hits[0].Revision != 1 {
		t.Fatalf("rollback: %+v", hits)
	}
	source.Passages = nil
	if err := replaceCollectionSource(t.Context(), db, scope, source); err != nil {
		t.Fatal(err)
	}
	source.Revision = 1
	if err := replaceCollectionSource(t.Context(), db, scope, source); !errors.Is(err, plugin.ErrCollectionChanged) {
		t.Fatalf("late write: %v", err)
	}
	if hits := findPassages(t, db, query); len(hits) != 0 {
		t.Fatalf("deleted: %+v", hits)
	}
}

func TestCollectionReplacementDeletesOldTerms(t *testing.T) {
	db := openCollectionIndex(t)
	scope := getCollectionScope()
	publishPassage(t, db, scope, "old", "wolves")
	source := CollectionSource{ID: "old", Revision: 2, Kind: "article", Passages: []CollectionPassage{
		{Selector: "reply", GroupID: "group", Text: "bears"},
	}}
	if err := replaceCollectionSource(t.Context(), db, scope, source); err != nil {
		t.Fatal(err)
	}
	query := plugin.CollectionQuery{Scope: scope, Kind: "article", Text: "wolves", Each: 1, Limit: 1}
	if hits := findPassages(t, db, query); len(hits) != 0 {
		t.Fatalf("old words: %+v", hits)
	}
	query.Text = "bears"
	if hits := findPassages(t, db, query); len(hits) != 1 || hits[0].Revision != 2 {
		t.Fatalf("new words: %+v", hits)
	}
	source.Passages[0].Text = "foxes"
	if err := replaceCollectionSource(t.Context(), db, scope, source); !errors.Is(err, plugin.ErrCollectionChanged) {
		t.Fatalf("conflicting retry: %v", err)
	}
}

func TestCollectionExposesOnlyAHashAndLocator(t *testing.T) {
	db := openCollectionIndex(t)
	scope := getCollectionScope()
	publishPassage(t, db, scope, "old", "волки 🐺")
	var text sql.NullString
	if err := db.QueryRowContext(t.Context(), "SELECT text FROM plugin_passages_fts").Scan(&text); err != nil || text.Valid {
		t.Fatalf("stored Text: %v, %v", text, err)
	}
	query := plugin.CollectionQuery{Scope: scope, Kind: "article", Text: "волки", Each: 1, Limit: 1}
	hits := findPassages(t, db, query)
	if len(hits) != 1 || hits[0].Hash != computeHash("волки 🐺") || hits[0].Length != int64(len("волки 🐺")) {
		t.Fatalf("locator: %+v", hits)
	}
}

func TestCollectionRejectsInvalidLocators(t *testing.T) {
	for _, p := range []CollectionPassage{
		{Text: "x", Start: math.MaxInt64},
		{Text: "x", Start: -1},
		{Text: "\xff"},
	} {
		if p.isValid() {
			t.Errorf("accepted %+v", p)
		}
	}
}

func TestCollectionDeltaPreservesOtherSelectorsAndReplaysAsSnapshot(t *testing.T) {
	db := openCollectionIndex(t)
	c := NewCollections(db, db)
	scope := getCollectionScope()
	publishPassage(t, db, scope, "old", "wolves")
	query := plugin.CollectionQuery{Scope: scope, Kind: "article", Text: "wolves", Each: 1, Limit: 1}
	before := findPassages(t, db, query)
	delta := CollectionSource{ID: "old", Kind: "article", Revision: 2, BaseRevision: 1, Passages: []CollectionPassage{{Ordinal: -1, Text: "Atlas"}}}
	if err := c.Publish(t.Context(), scope, delta); err != nil {
		t.Fatal(err)
	}
	if err := c.Verify(t.Context(), scope, before); !errors.Is(err, plugin.ErrCollectionChanged) {
		t.Fatalf("obsolete locator: %v", err)
	}
	after := findPassages(t, db, query)
	if len(after) != 1 || after[0].Row != before[0].Row || after[0].Revision != 2 {
		t.Fatalf("unchanged reply: %+v", after)
	}
	delta.BaseRevision = 0
	delta.Passages = append(delta.Passages, CollectionPassage{Selector: "reply", GroupID: "group", Text: "wolves"})
	if err := c.Publish(t.Context(), scope, delta); err != nil {
		t.Fatalf("replayed snapshot: %v", err)
	}
}

func TestCollectionPolicyInvalidatesTheOldScope(t *testing.T) {
	db := openCollectionIndex(t)
	c := NewCollections(db, db)
	scope, err := c.SetEnabled(t.Context(), "one", "owner", "new", true)
	if err != nil {
		t.Fatal(err)
	}
	publishPassage(t, db, scope, "old", "wolves")
	if _, err := c.SetEnabled(t.Context(), "one", "owner", "new", false); err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetScope(t.Context(), "one", "owner", "new"); !errors.Is(err, plugin.ErrCollectionChanged) {
		t.Fatalf("disabled scope: %v", err)
	}
	active, err := c.SetEnabled(t.Context(), "one", "owner", "new", true)
	if err != nil || active.Generation <= scope.Generation {
		t.Fatalf("renewed scope: %+v, %v", active, err)
	}
	if err := c.Publish(t.Context(), scope, CollectionSource{ID: "old", Kind: "article", Revision: 2}); !errors.Is(err, plugin.ErrCollectionChanged) {
		t.Fatalf("stale write: %v", err)
	}
}

func TestClearCollectionInvalidatesWritesAndKeepsOtherVaults(t *testing.T) {
	db := openCollectionIndex(t)
	scope := getCollectionScope()
	other := scope
	other.VaultID = "two"
	publishPassage(t, db, scope, "old", "wolves")
	publishPassage(t, db, other, "old", "wolves")
	if err := NewCollections(db, db).Clear(t.Context(), scope); err != nil {
		t.Fatal(err)
	}
	if err := replaceCollectionSource(t.Context(), db, scope, CollectionSource{ID: "old", Revision: 2, Kind: "article"}); !errors.Is(err, plugin.ErrCollectionChanged) {
		t.Fatalf("late write: %v", err)
	}
	var count int
	if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM plugin_passages_fts").Scan(&count); err != nil || count != 1 {
		t.Fatalf("FTS rows: %d, %v", count, err)
	}
	query := plugin.CollectionQuery{Scope: other, Kind: "article", Text: "wolves", Each: 1, Limit: 1}
	if hits := findPassages(t, db, query); len(hits) != 1 {
		t.Fatalf("other vault: %+v", hits)
	}
}
