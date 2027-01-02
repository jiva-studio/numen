package searchquery

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchrun"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexgeneration"
	"github.com/jiva-studio/numen/libs/shared/note/ulid"
)

func TestTaskSummaryUsesTheFirstEightyRunes(t *testing.T) {
	t.Parallel()
	text := strings.Repeat("я", 80)
	for input, want := range map[string]string{
		text:                       text,
		text + "б":                 text + "…",
		"  words(\n  \"tide\" )  ": "words( \"tide\" )",
	} {
		if got := getAbout(input); got != want {
			t.Errorf("getAbout(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestSearchStartReportsMissingEntropy(t *testing.T) {
	t.Parallel()
	kept := NewSearches(nil, nil, testsupport.NewClock(), nil, searchrun.DefaultPolicy())
	start := StartSearch{kept: kept}
	id, err := start.Execute(t.Context(), searchrun.Start{Owner: "reader", Query: "words(\"tide\")"})
	if !errors.Is(err, ulid.ErrNoEntropy) || id != "" || len(kept.Store.ListSearches()) != 0 {
		t.Errorf("start = %q, %v, want no search and ErrNoEntropy", id, err)
	}
}

func TestZeroWaitReturnsTheRunningRecord(t *testing.T) {
	t.Parallel()
	clock := testsupport.NewClock()
	kept := NewSearches(nil, nil, clock, nil, searchrun.DefaultPolicy())
	kept.Store.AddSearch(searchrun.Record{ID: "active", AccessedAt: clock.Now(), Start: searchrun.Start{Owner: "reader"}, IsRunning: true})
	get := GetSearch{kept: kept, generations: indexgeneration.New("epoch")}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	page, err := get.Execute(ctx, Read{ID: "active", Owner: "reader"})
	if err != nil || !page.Record.IsRunning {
		t.Errorf("immediate read = %+v, %v", page, err)
	}
}

func TestSharedStartRefreshesAccessTime(t *testing.T) {
	clock := testsupport.NewClock()
	kept := NewSearches(nil, nil, clock, nil, searchrun.DefaultPolicy())
	request := searchrun.Start{Owner: "reader", Query: `words("tide")`}
	kept.Store.AddSearch(searchrun.Record{ID: "active", AccessedAt: clock.Now(), Start: request, IsRunning: true, Holders: 1})
	clock.Advance(time.Minute)
	start := StartSearch{kept: kept}
	id, err := start.Execute(t.Context(), request)
	record, _, found := kept.Store.FindSearch("active")
	if err != nil || id != "active" || !found || !record.AccessedAt.Equal(clock.Now()) || record.Holders != 2 {
		t.Errorf("shared start = %q, %v, record = %+v, want two holders and updated access time", id, err, record)
	}
}

func TestReadOfStoppedSearchDoesNotWait(t *testing.T) {
	t.Parallel()
	clock := testsupport.NewClock()
	kept := NewSearches(nil, nil, clock, nil, searchrun.DefaultPolicy())
	kept.Store.AddSearch(searchrun.Record{ID: "done", AccessedAt: clock.Now(), Start: searchrun.Start{Owner: "reader"}})
	get := GetSearch{kept: kept, generations: indexgeneration.New("epoch")}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	page, err := get.Execute(ctx, Read{ID: "done", Owner: "reader", Wait: time.Second})
	if err != nil || page.Record.ID != "done" {
		t.Errorf("read finished search = %+v, %v", page, err)
	}
}

func TestWaitReportsCancellationAndRemoval(t *testing.T) {
	t.Parallel()
	clock := testsupport.NewClock()
	kept := NewSearches(nil, nil, clock, nil, searchrun.DefaultPolicy())
	get := GetSearch{kept: kept}
	req := Read{ID: "removed", Wait: time.Second}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := get.wait(ctx, req, make(chan struct{})); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled wait = %v, want context.Canceled", err)
	}
	stopped := make(chan struct{})
	close(stopped)
	if _, err := get.wait(t.Context(), req, stopped); !errors.Is(err, searchrun.ErrNotFound) {
		t.Errorf("removed search = %v, want ErrNotFound", err)
	}
}

func TestWaitUpdatesTheLastReadTime(t *testing.T) {
	t.Parallel()
	clock := testsupport.NewClock()
	kept := NewSearches(nil, nil, clock, nil, searchrun.DefaultPolicy())
	stopped := kept.Store.AddSearch(searchrun.Record{ID: "done", AccessedAt: clock.Now()})
	get := GetSearch{kept: kept}
	clock.Advance(time.Minute)
	_, err := get.wait(t.Context(), Read{ID: "done", Wait: time.Second}, stopped)
	record, _, found := kept.Store.FindSearch("done")
	if err != nil || !found || !record.AccessedAt.Equal(clock.Now()) {
		t.Errorf("last read = %v, found = %v, err = %v", record.AccessedAt, found, err)
	}
}

func TestUnknownSearchCannotBeReadByAnEmptyOwner(t *testing.T) {
	t.Parallel()
	kept := NewSearches(nil, nil, testsupport.NewClock(), nil, searchrun.DefaultPolicy())
	if _, err := kept.Find("", "absent"); !errors.Is(err, searchrun.ErrNotFound) {
		t.Errorf("missing search = %v, want ErrNotFound", err)
	}
}

func TestSlotCancellationAfterGrantReturnsTheCapacity(t *testing.T) {
	t.Parallel()
	slots := NewSearchSlots(0)
	slots.leave(make(chan struct{}))
	if slots.free != 1 {
		t.Errorf("available slots = %d, want 1", slots.free)
	}
}

func TestChangingAStoppedSearchKeepsTheStopChannelClosed(t *testing.T) {
	t.Parallel()
	store := NewStore()
	stopped := store.AddSearch(searchrun.Record{ID: "done"})
	if !store.ChangeSearch("done", func(record *searchrun.Record) { record.Holders = 2 }) {
		t.Fatal("stored search was missing")
	}
	select {
	case <-stopped:
	default:
		t.Error("stop channel reopened")
	}
}
