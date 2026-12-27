package searchquery_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchrun"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/searchquery"
)

func TestChangeSearchOfAnUnknownIDChangesNothing(t *testing.T) {
	store := searchquery.NewStore()
	store.AddSearch(searchrun.Record{ID: "tide-1", IsRunning: true})

	isChanged := store.ChangeSearch("tide-2", func(r *searchrun.Record) { t.Fatalf("changed %+v", *r) })

	if isChanged {
		t.Fatal("ChangeSearch of an unknown id reported a change")
	}
}

func TestASearchAddedStoppedHasItsStopClosed(t *testing.T) {
	store := searchquery.NewStore()

	stopped := store.AddSearch(searchrun.Record{ID: "tide-3"})

	select {
	case <-stopped:
	default:
		t.Fatal("the stop of a search added stopped is open")
	}
}

func TestFindSearchOfARemovedSearchFindsNothing(t *testing.T) {
	store := searchquery.NewStore()
	store.AddSearch(searchrun.Record{ID: "tide-4", IsRunning: true})
	store.RemoveSearches([]searchrun.ID{"tide-4"})

	if record, stopped, isFound := store.FindSearch("tide-4"); isFound || stopped != nil {
		t.Fatalf("FindSearch() = (%+v, %v, %v), want nothing", record, stopped, isFound)
	}
}
