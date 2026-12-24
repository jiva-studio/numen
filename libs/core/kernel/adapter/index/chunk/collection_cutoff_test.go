package chunk

import (
	"database/sql"
	"errors"
	"testing"
)

func publishCutoffChat(t *testing.T, db *sql.DB, scope CollectionScope, id string) {
	t.Helper()
	source := CollectionSource{ID: id, Kind: "chat", Revision: 1, Passages: []CollectionPassage{
		{Turn: -1, Text: "wolves wolves wolves"},
		{Selector: "old", RunID: "first", Turn: 0, Text: "wolves"},
		{Selector: "old", RunID: "first", Turn: 0, Start: 6, Text: "wolves in the woods"},
		{Selector: "question", RunID: "active", Turn: 1, Text: "wolves wolves"},
		{Selector: "answer", RunID: "active", Turn: 1, Text: "wolves wolves wolves"},
		{Selector: "later", RunID: "next", Turn: 2, Text: "wolves wolves wolves wolves"},
	}}
	if err := NewCollections(db, db).Publish(t.Context(), scope, source); err != nil {
		t.Fatal(err)
	}
}

func TestCollectionBeforeRun_PrecedesLexicalAndVectorRanking(t *testing.T) {
	db := openCollectionIndex(t)
	scope := getCollectionScope()
	publishCutoffChat(t, db, scope, "chat")
	publishCutoffChat(t, db, scope, "other")
	for _, job := range getPendingJobs(t, db, scope, "first") {
		if job.Hit.Selector == "old" {
			saveCollectionVector(t, db, job, 1, 1)
		} else {
			saveCollectionVector(t, db, job, 1, 0)
		}
	}
	words := CollectionQuery{Scope: scope, Kind: "chat", Text: "wolves", OnlyID: "chat", BeforeRunID: "active", Each: 2, Limit: 1}
	meaning := getCollectionVectorQuery()
	meaning.OnlyID, meaning.BeforeRunID = "chat", "active"
	for _, hits := range [][]CollectionHit{findPassages(t, db, words), findVectorHits(t, db, meaning)} {
		if len(hits) != 1 || hits[0].SourceID != "chat" || hits[0].Selector != "old" {
			t.Fatalf("earlier passages: %+v", hits)
		}
	}
}

func TestCollectionBeforeRun_KeepsBothRangesOfOneMessage(t *testing.T) {
	db := openCollectionIndex(t)
	scope := getCollectionScope()
	publishCutoffChat(t, db, scope, "chat")
	query := CollectionQuery{Scope: scope, Kind: "chat", Text: "wolves", OnlyID: "chat", BeforeRunID: "active", Each: 10, Limit: 10}
	hits := findPassages(t, db, query)
	if len(hits) != 2 || hits[0].Selector != "old" || hits[1].Selector != "old" || hits[0].Start == hits[1].Start {
		t.Fatalf("ranges: %+v", hits)
	}
}

func TestCollectionBeforeRun_RejectsAnAnchorFromAnotherVault(t *testing.T) {
	db := openCollectionIndex(t)
	scope := getCollectionScope()
	publishPassage(t, db, scope, "chat", "wolves")
	other := scope
	other.VaultID = "two"
	publishCutoffChat(t, db, other, "chat")
	words := CollectionQuery{Scope: scope, Kind: "chat", Text: "wolves", OnlyID: "chat", BeforeRunID: "active", Each: 1, Limit: 1}
	if hits := findPassages(t, db, words); len(hits) != 0 {
		t.Fatalf("foreign anchor: %+v", hits)
	}
}

func TestCollectionBeforeRun_RejectsMissingAnchor(t *testing.T) {
	db := openCollectionIndex(t)
	scope := getCollectionScope()
	publishCutoffChat(t, db, scope, "chat")
	publishPassage(t, db, scope, "other", "wolves")
	for _, job := range getPendingJobs(t, db, scope, "first") {
		saveCollectionVector(t, db, job, 1, 0)
	}
	for _, run := range []string{"missing", "first", "run"} {
		words := CollectionQuery{Scope: scope, Kind: "chat", Text: "wolves", OnlyID: "chat", BeforeRunID: run, Each: 1, Limit: 1}
		meaning := getCollectionVectorQuery()
		meaning.OnlyID, meaning.BeforeRunID = "chat", run
		if len(findPassages(t, db, words)) != 0 || len(findVectorHits(t, db, meaning)) != 0 {
			t.Fatalf("unexpected match for %q", run)
		}
	}
}

func TestCollectionBeforeRun_RejectsIncompleteScope(t *testing.T) {
	db := openCollectionIndex(t)
	index := NewCollections(db, db)
	for _, filter := range []CollectionQuery{
		{OnlyID: "chat"}, {BeforeRunID: "run"}, {OnlyID: "chat", BeforeRunID: "run", ExcludeID: "chat"},
	} {
		filter.Scope, filter.Kind, filter.Text, filter.Each, filter.Limit = getCollectionScope(), "chat", "wolves", 1, 1
		meaning := getCollectionVectorQuery()
		meaning.OnlyID, meaning.BeforeRunID, meaning.ExcludeID = filter.OnlyID, filter.BeforeRunID, filter.ExcludeID
		if _, err := index.FindLexical(t.Context(), filter); !errors.Is(err, ErrInvalidCollection) {
			t.Fatalf("lexical: %v", err)
		}
		if _, err := index.FindVectors(t.Context(), meaning); !errors.Is(err, ErrInvalidCollection) {
			t.Fatalf("vector: %v", err)
		}
	}
}

func TestCollectionRejectsMissingOrMisplacedRunMetadata(t *testing.T) {
	db := openCollectionIndex(t)
	for _, p := range []CollectionPassage{
		{Selector: "reply", Text: "wolves"},
		{Selector: "reply", RunID: "run", Turn: -1, Text: "wolves"},
		{Text: "wolves", Turn: -1, RunID: "run"},
		{Text: "wolves"},
	} {
		source := CollectionSource{ID: "chat", Kind: "chat", Revision: 1, Passages: []CollectionPassage{p}}
		if err := NewCollections(db, db).Publish(t.Context(), getCollectionScope(), source); !errors.Is(err, ErrInvalidCollection) {
			t.Fatalf("invalid passage: %+v, %v", p, err)
		}
	}
}
