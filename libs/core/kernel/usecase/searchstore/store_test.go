package searchstore_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchrun"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/searchstore"
)

func TestChangeSearchOfAnUnknownIDChangesNothing(t *testing.T) {
	store := searchstore.New()
	store.AddSearch(searchrun.Record{ID: "tide-1", IsRunning: true})

	isChanged := store.ChangeSearch("tide-2", func(r *searchrun.Record) { t.Fatalf("changed %+v", *r) })

	if isChanged {
		t.Fatal("ChangeSearch of an unknown id reported a change")
	}
}
