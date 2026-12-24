package chunk

import (
	"errors"
	"testing"
)

func TestClearPluginFencesEveryCollectionOfOneVault(t *testing.T) {
	db := openCollectionIndex(t)
	scope := getCollectionScope()
	other := scope
	other.VaultID = "two"
	private := scope
	private.Collection = "private"
	for _, target := range []CollectionScope{scope, private, other} {
		publishPassage(t, db, target, "source", string(target.VaultID)+target.Collection)
	}
	job := getPendingJobs(t, db, scope, "first")[0]
	saveCollectionVector(t, db, job, 1, 0)
	storage := NewCollections(db, db)
	if err := storage.ClearPlugin(t.Context(), scope.VaultID, scope.PluginID); err != nil {
		t.Fatal(err)
	}
	if err := job.save(t.Context(), db, []float32{1, 0}); !errors.Is(err, ErrCollectionChanged) {
		t.Fatalf("late vector: %v", err)
	}
	if count := countCollectionVectors(t, db); count != 0 {
		t.Fatalf("vectors: %d", count)
	}
	for _, target := range []CollectionScope{scope, private} {
		if _, err := storage.GetScope(t.Context(), target.VaultID, target.PluginID, target.Collection); !errors.Is(err, ErrCollectionChanged) {
			t.Fatalf("old collection: %v", err)
		}
	}
	if _, err := storage.GetScope(t.Context(), other.VaultID, other.PluginID, other.Collection); err != nil {
		t.Fatal(err)
	}
}
