package chunk

import (
	"context"
	"database/sql"
	"errors"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"testing"
	"time"
)

func getPendingJobs(t *testing.T, db *sql.DB, scope plugin.CollectionScope, recipe string) []plugin.CollectionVectorJob {
	t.Helper()
	jobs, err := NewSearch(db).getPendingCollectionEmbeddings(t.Context(), scope, recipe, 20)
	if err != nil {
		t.Fatal(err)
	}
	return jobs
}

func saveCollectionVector(t *testing.T, db *sql.DB, job plugin.CollectionVectorJob, values ...float32) {
	t.Helper()
	if err := saveCollectionEmbedding(t.Context(), db, job, values); err != nil {
		t.Fatal(err)
	}
}

func findVectorHits(t *testing.T, db *sql.DB, q plugin.CollectionVectorQuery) []plugin.CollectionHit {
	t.Helper()
	hits, err := NewSearch(db).findCollectionVectors(t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	return hits
}

func getCollectionVectorQuery() plugin.CollectionVectorQuery {
	return plugin.CollectionVectorQuery{Scope: getCollectionScope(), Kind: "article", Recipe: "first",
		Vector: []float32{1, 0}, Floor: 0.5, Each: 1, Limit: 1}
}

func TestCollectionVectorsExcludeTheClosestChatBeforeLimiting(t *testing.T) {
	db := openCollectionIndex(t)
	q := getCollectionVectorQuery()
	publishPassage(t, db, q.Scope, "active", "wolves")
	publishPassage(t, db, q.Scope, "old", "pack of canines")
	other := q.Scope
	other.VaultID = "two"
	publishPassage(t, db, other, "hidden", "wild animals")
	jobs := getPendingJobs(t, db, q.Scope, q.Recipe)
	if len(jobs) != 2 {
		t.Fatalf("pending: %+v", jobs)
	}
	saveCollectionVector(t, db, jobs[0], 1, 0)
	saveCollectionVector(t, db, jobs[1], 0.8, 0.6)
	saveCollectionVector(t, db, getPendingJobs(t, db, other, q.Recipe)[0], 1, 0)
	q.ExcludeID = "active"
	hits := findVectorHits(t, db, q)
	if len(hits) != 1 || hits[0].SourceID != "old" || hits[0].Score < 0.70 || hits[0].Score > 0.71 {
		t.Fatalf("excluded: %+v", hits)
	}
	q.Floor = 0.9
	if hits := findVectorHits(t, db, q); len(hits) != 0 {
		t.Fatalf("below Floor: %+v", hits)
	}
}

func TestCollectionVectorLimitCountsSourcesBeforeTruncating(t *testing.T) {
	hits := []plugin.CollectionHit{
		{Row: 1, SourceID: "first", Selector: "a", Score: 0.9},
		{Row: 2, SourceID: "first", Selector: "b", Score: 0.8},
		{Row: 3, SourceID: "second", Selector: "a", Score: 0.7},
	}
	got := rankCollectionVectors(hits, 1, 2)
	if len(got) != 2 || got[0].Row != 1 || got[1].Row != 3 {
		t.Fatalf("per-source cap: %+v", got)
	}
}

func TestCollectionVectorsShareStorageAndKeepBothAddresses(t *testing.T) {
	db := openCollectionIndex(t)
	q := getCollectionVectorQuery()
	q.Limit = 2
	publishPassage(t, db, q.Scope, "first", "wolves")
	publishPassage(t, db, q.Scope, "second", "wolves")
	saveCollectionVector(t, db, getPendingJobs(t, db, q.Scope, q.Recipe)[0], 1, 0)
	if pending := getPendingJobs(t, db, q.Scope, q.Recipe); len(pending) != 0 {
		t.Fatalf("shared vectors: %+v", pending)
	}
	hits := findVectorHits(t, db, q)
	if len(hits) != 2 || hits[0].SourceID != "first" || hits[1].SourceID != "second" {
		t.Fatalf("addresses: %+v", hits)
	}
	removeCollectionSource(t, db, "first")
	if hits := findVectorHits(t, db, q); len(hits) != 1 || hits[0].SourceID != "second" {
		t.Fatalf("retained: %+v", hits)
	}
	removeCollectionSource(t, db, "second")
	if count := countCollectionVectors(t, db); count != 0 {
		t.Fatalf("orphan vectors: %d", count)
	}
}

func removeCollectionSource(t *testing.T, db *sql.DB, id string) {
	t.Helper()
	if err := replaceCollectionSource(t.Context(), db, getCollectionScope(), CollectionSource{ID: id, Kind: "article", Revision: 2}); err != nil {
		t.Fatal(err)
	}
}

func countCollectionVectors(t *testing.T, db *sql.DB) int {
	t.Helper()
	var count int
	if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM vectors").Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestCollectionVectorsPreserveAFileReference(t *testing.T) {
	db := openCollectionIndex(t)
	scope := getCollectionScope()
	publishPassage(t, db, scope, "old", "wolves")
	job := getPendingJobs(t, db, scope, "first")[0]
	saveCollectionVector(t, db, job, 1, 0)
	if _, err := db.ExecContext(t.Context(), "INSERT INTO chunks VALUES (?)", job.Hit.Hash); err != nil {
		t.Fatal(err)
	}
	if err := NewCollections(db, db).Clear(t.Context(), scope); err != nil {
		t.Fatal(err)
	}
	if count := countCollectionVectors(t, db); count != 1 {
		t.Fatalf("file vector count: %d", count)
	}
}

func TestCollectionEmbeddingRejectsLateResults(t *testing.T) {
	for _, change := range []string{"revision", "delete", "disable", "recipe"} {
		t.Run(change, func(t *testing.T) {
			db := openCollectionIndex(t)
			scope := getCollectionScope()
			publishPassage(t, db, scope, "old", "wolves")
			job := getPendingJobs(t, db, scope, "first")[0]
			changeCollection(t, db, change)
			if err := saveCollectionEmbedding(t.Context(), db, job, []float32{1, 0}); !errors.Is(err, plugin.ErrCollectionChanged) {
				t.Fatalf("late result: %v", err)
			}
			if count := countCollectionVectors(t, db); count != 0 {
				t.Fatalf("late vector count: %d", count)
			}
		})
	}
}

func changeCollection(t *testing.T, db *sql.DB, change string) {
	t.Helper()
	var err error
	switch change {
	case "revision":
		source := CollectionSource{ID: "old", Kind: "article", Revision: 2, Passages: []CollectionPassage{
			{Selector: "reply", GroupID: "group", Text: "wolves"},
		}}
		err = replaceCollectionSource(t.Context(), db, getCollectionScope(), source)
	case "delete":
		removeCollectionSource(t, db, "old")
	case "disable":
		err = NewCollections(db, db).Clear(t.Context(), getCollectionScope())
	case "recipe":
		_, err = db.ExecContext(t.Context(), "UPDATE coarse_recipe SET recipe = 'second'")
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestCollectionEmbedding_RejectsWrongWidthAtCommit(t *testing.T) {
	db := openCollectionIndex(t)
	scope := getCollectionScope()
	publishPassage(t, db, scope, "old", "wolves")
	job := getPendingJobs(t, db, scope, "first")[0]
	if err := saveCollectionEmbedding(t.Context(), db, job, []float32{1}); !errors.Is(err, ErrInvalidCollection) {
		t.Fatalf("wrong width: %v", err)
	}
	if count := countCollectionVectors(t, db); count != 0 {
		t.Fatalf("vector count: %d", count)
	}
}

func TestCollectionEmbeddingStopsOnCancellation(t *testing.T) {
	db := openCollectionIndex(t)
	scope := getCollectionScope()
	publishPassage(t, db, scope, "old", "wolves")
	job := getPendingJobs(t, db, scope, "first")[0]
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := saveCollectionEmbedding(ctx, db, job, []float32{1, 0}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled job: %v", err)
	}
	expired, stop := context.WithDeadline(t.Context(), time.Unix(0, 0))
	defer stop()
	if err := saveCollectionEmbedding(expired, db, job, []float32{1, 0}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expired job: %v", err)
	}
	if count := countCollectionVectors(t, db); count != 0 {
		t.Fatalf("canceled vector count: %d", count)
	}
}

func TestCollectionModelChangeRebuildsOnlyTheActiveRecipe(t *testing.T) {
	db := openCollectionIndex(t)
	q := getCollectionVectorQuery()
	publishPassage(t, db, q.Scope, "old", "wolves")
	saveCollectionVector(t, db, getPendingJobs(t, db, q.Scope, q.Recipe)[0], 1, 0)
	changeCollection(t, db, "recipe")
	if hits := findVectorHits(t, db, q); len(hits) != 0 {
		t.Fatalf("obsolete Recipe: %+v", hits)
	}
	q.Recipe = "second"
	saveCollectionVector(t, db, getPendingJobs(t, db, q.Scope, q.Recipe)[0], 0, 1)
	q.Vector = []float32{0, 1}
	if hits := findVectorHits(t, db, q); len(hits) != 1 || hits[0].Score != 1 {
		t.Fatalf("new Recipe: %+v", hits)
	}
}

func TestCollectionWithoutAModelKeepsWordSearch(t *testing.T) {
	db := openCollectionIndex(t)
	q := getCollectionVectorQuery()
	publishPassage(t, db, q.Scope, "old", "wolves")
	q.Recipe = ""
	if hits := findVectorHits(t, db, q); len(hits) != 0 {
		t.Fatalf("without a model: %+v", hits)
	}
	words := plugin.CollectionQuery{Scope: q.Scope, Kind: "article", Text: "wolves", Each: 1, Limit: 1}
	if hits := findPassages(t, db, words); len(hits) != 1 || hits[0].SourceID != "old" {
		t.Fatalf("word search: %+v", hits)
	}
}
