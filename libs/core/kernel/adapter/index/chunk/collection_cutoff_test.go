package chunk

import (
	"database/sql"
	"errors"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"testing"
)

func publishOrderedSource(t *testing.T, db *sql.DB, scope plugin.CollectionScope, id string) {
	t.Helper()
	source := CollectionSource{ID: id, Kind: "article", Revision: 1, Passages: []CollectionPassage{
		{Ordinal: -1, Text: "wolves wolves wolves"},
		{Selector: "old", GroupID: "first", Ordinal: 0, Text: "wolves"},
		{Selector: "old", GroupID: "first", Ordinal: 0, Start: 6, Text: "wolves in the woods"},
		{Selector: "first-part", GroupID: "active", Ordinal: 1, Text: "wolves wolves"},
		{Selector: "second-part", GroupID: "active", Ordinal: 1, Text: "wolves wolves wolves"},
		{Selector: "later", GroupID: "next", Ordinal: 2, Text: "wolves wolves wolves wolves"},
	}}
	if err := NewCollections(db, db).Publish(t.Context(), scope, source); err != nil {
		t.Fatal(err)
	}
}

func TestCollectionBeforeGroup_PrecedesLexicalAndVectorRanking(t *testing.T) {
	db := openCollectionIndex(t)
	scope := getCollectionScope()
	publishOrderedSource(t, db, scope, "article")
	publishOrderedSource(t, db, scope, "other")
	for _, job := range getPendingJobs(t, db, scope, "first") {
		if job.Hit.Selector == "old" {
			saveCollectionVector(t, db, job, 1, 1)
		} else {
			saveCollectionVector(t, db, job, 1, 0)
		}
	}
	words := plugin.CollectionQuery{Scope: scope, Kind: "article", Text: "wolves", OnlyID: "article", BeforeGroupID: "active", Each: 2, Limit: 1}
	meaning := getCollectionVectorQuery()
	meaning.OnlyID, meaning.BeforeGroupID = "article", "active"
	for _, hits := range [][]plugin.CollectionHit{findPassages(t, db, words), findVectorHits(t, db, meaning)} {
		if len(hits) != 1 || hits[0].SourceID != "article" || hits[0].Selector != "old" {
			t.Fatalf("earlier passages: %+v", hits)
		}
	}
}

func TestCollectionBeforeGroup_KeepsBothRangesOfOneSelector(t *testing.T) {
	db := openCollectionIndex(t)
	scope := getCollectionScope()
	publishOrderedSource(t, db, scope, "article")
	query := plugin.CollectionQuery{Scope: scope, Kind: "article", Text: "wolves", OnlyID: "article", BeforeGroupID: "active", Each: 10, Limit: 10}
	hits := findPassages(t, db, query)
	if len(hits) != 2 || hits[0].Selector != "old" || hits[1].Selector != "old" || hits[0].Start == hits[1].Start {
		t.Fatalf("ranges: %+v", hits)
	}
}

func TestCollectionBeforeGroup_RejectsAnAnchorFromAnotherVault(t *testing.T) {
	db := openCollectionIndex(t)
	scope := getCollectionScope()
	publishPassage(t, db, scope, "article", "wolves")
	other := scope
	other.VaultID = "two"
	publishOrderedSource(t, db, other, "article")
	words := plugin.CollectionQuery{Scope: scope, Kind: "article", Text: "wolves", OnlyID: "article", BeforeGroupID: "active", Each: 1, Limit: 1}
	if hits := findPassages(t, db, words); len(hits) != 0 {
		t.Fatalf("foreign anchor: %+v", hits)
	}
}

func TestCollectionBeforeGroup_RejectsMissingAnchor(t *testing.T) {
	db := openCollectionIndex(t)
	scope := getCollectionScope()
	publishOrderedSource(t, db, scope, "article")
	publishPassage(t, db, scope, "other", "wolves")
	for _, job := range getPendingJobs(t, db, scope, "first") {
		saveCollectionVector(t, db, job, 1, 0)
	}
	for _, group := range []string{"missing", "first", "group"} {
		words := plugin.CollectionQuery{Scope: scope, Kind: "article", Text: "wolves", OnlyID: "article", BeforeGroupID: group, Each: 1, Limit: 1}
		meaning := getCollectionVectorQuery()
		meaning.OnlyID, meaning.BeforeGroupID = "article", group
		if len(findPassages(t, db, words)) != 0 || len(findVectorHits(t, db, meaning)) != 0 {
			t.Fatalf("unexpected match for %q", group)
		}
	}
}

func TestCollectionBeforeGroup_RejectsIncompleteScope(t *testing.T) {
	db := openCollectionIndex(t)
	index := NewCollections(db, db)
	for _, filter := range []plugin.CollectionQuery{
		{OnlyID: "article"}, {BeforeGroupID: "group"}, {OnlyID: "article", BeforeGroupID: "group", ExcludeID: "article"},
	} {
		filter.Scope, filter.Kind, filter.Text, filter.Each, filter.Limit = getCollectionScope(), "article", "wolves", 1, 1
		meaning := getCollectionVectorQuery()
		meaning.OnlyID, meaning.BeforeGroupID, meaning.ExcludeID = filter.OnlyID, filter.BeforeGroupID, filter.ExcludeID
		if _, err := index.FindLexical(t.Context(), filter); !errors.Is(err, ErrInvalidCollection) {
			t.Fatalf("lexical: %v", err)
		}
		if _, err := index.FindVectors(t.Context(), meaning); !errors.Is(err, ErrInvalidCollection) {
			t.Fatalf("vector: %v", err)
		}
	}
}

func TestCollectionGroup_RejectsInvalidOrder(t *testing.T) {
	db := openCollectionIndex(t)
	for _, p := range []CollectionPassage{
		{Selector: "part", Ordinal: 1, Text: "wolves"},
		{Selector: "part", GroupID: "group", Ordinal: -1, Text: "wolves"},
		{Text: "wolves", Ordinal: -2},
		{Text: "wolves", GroupID: "\xff"},
	} {
		source := CollectionSource{ID: "article", Kind: "article", Revision: 1, Passages: []CollectionPassage{p}}
		if err := NewCollections(db, db).Publish(t.Context(), getCollectionScope(), source); !errors.Is(err, ErrInvalidCollection) {
			t.Fatalf("invalid passage: %+v, %v", p, err)
		}
	}
}

func TestCollectionGroup_AllowsOpaqueSelectorsAndUnorderedPassages(t *testing.T) {
	db := openCollectionIndex(t)
	scope := getCollectionScope()
	source := CollectionSource{ID: "article", Kind: "article", Revision: 1, Passages: []CollectionPassage{
		{Selector: "unordered", Text: "wolves"},
		{GroupID: "first", Ordinal: 0, Text: "wolves"},
		{GroupID: "second", Ordinal: 1, Start: 10, Text: "wolves"},
	}}
	if err := NewCollections(db, db).Publish(t.Context(), scope, source); err != nil {
		t.Fatal(err)
	}
	query := plugin.CollectionQuery{Scope: scope, Kind: source.Kind, Text: "wolves", OnlyID: source.ID,
		BeforeGroupID: "second", Each: 10, Limit: 10}
	hits := findPassages(t, db, query)
	if len(hits) != 1 || hits[0].Selector != "" || hits[0].Start != 0 {
		t.Fatalf("grouped passages: %+v", hits)
	}
}
