package logfiles

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
)

func TestWatchDeliversEntriesAndRemovesOnlyTheCanceledWatcher(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		entries := NewEntries()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		first := entries.Watch(ctx, nil)
		other, stop := context.WithCancel(t.Context())
		defer stop()
		second := entries.Watch(other, nil)
		if <-first != nil || <-second != nil {
			t.Fatal("the initial snapshots should be nil")
		}
		if cap(first) != 16 {
			t.Errorf("watch capacity = %d, want 16", cap(first))
		}
		entry := logs.Entry{Message: "saved", Properties: map[string]string{"count": "1"}}
		entries.Append(entry)
		entry.Properties["count"] = "2"
		for _, watcher := range []<-chan []logs.Entry{first, second} {
			if batch := <-watcher; len(batch) != 1 || batch[0].Properties["count"] != "1" {
				t.Fatalf("batch = %+v, want the original entry", batch)
			}
		}
		cancel()
		synctest.Wait()
		if _, ok := <-first; ok || len(entries.waiting) != 1 {
			t.Fatalf("after cancellation: first open = %t, watchers = %d", ok, len(entries.waiting))
		}
		entries.Append(logs.Entry{Message: "indexed"})
		if batch := <-second; len(batch) != 1 || batch[0].Message != "indexed" {
			t.Errorf("second watcher = %+v, want the new entry", batch)
		}
	})
}

func TestTheBufferKeepsTheMostRecentThousandEntries(t *testing.T) {
	entries := NewEntries()
	if MaxBufferedEntries != 1000 {
		t.Fatalf("buffer limit = %d, want 1000", MaxBufferedEntries)
	}
	for i := range 1001 {
		entries.Append(logs.Entry{Message: strconv.Itoa(i)})
	}
	snapshot := entries.items
	if len(snapshot) != 1000 || snapshot[0].Message != "1" || snapshot[999].Message != "1000" {
		t.Errorf("buffer length = %d, want entries 1 through 1000", len(snapshot))
	}
}

func TestInitialEntriesUseOnlyTheDiskPrefixBeforeMemory(t *testing.T) {
	day := time.Unix(0, 0).UTC()
	disk := []logs.Entry{{Time: day, Message: "old"}, {Time: day.Add(time.Second), Message: "first"}}
	memory := []logs.Entry{{Time: day.Add(time.Second), Message: "new"}}
	merged := mergeInitial(disk, memory)
	if len(merged) != 2 || merged[0].Message != "old" || merged[1].Message != "new" {
		t.Fatalf("merged = %+v, want old and new", merged)
	}
	disk[1].Time = day
	if got := mergeInitial(disk, memory); len(got) != 3 || got[1].Message != "first" {
		t.Errorf("merged disk prefix = %+v, want both earlier disk entries", got)
	}
	if got := mergeInitial(nil, nil); got != nil {
		t.Errorf("empty merge = %#v, want nil", got)
	}
	for _, one := range [][]logs.Entry{disk[:1], memory} {
		for _, got := range [][]logs.Entry{mergeInitial(one, nil), mergeInitial(nil, one)} {
			if len(got) != 1 || got[0].Message != one[0].Message {
				t.Fatalf("one entry = %+v, want %+v", got, one)
			}
		}
	}
}

func TestInitialEntriesFitTheBufferAfterMerging(t *testing.T) {
	disk := make([]logs.Entry, 1000)
	disk[1].Message = "oldest retained"
	memory := []logs.Entry{{Time: time.Unix(0, 0), Message: "latest"}}
	merged := mergeInitial(disk, memory)
	if len(merged) != 1000 || merged[0].Message != "oldest retained" || merged[999].Message != "latest" {
		t.Errorf("merged length = %d, want 1000 with the first disk entry dropped", len(merged))
	}
}

type entryClock struct {
	calls   int
	instant time.Time
}

func (c *entryClock) Now() time.Time {
	c.calls++
	return c.instant
}

func TestSinkUsesTheConfiguredLevelAndStampsOnlyUndatedEntries(t *testing.T) {
	entries := NewEntries()
	clock := &entryClock{instant: time.Unix(10, 0).UTC()}
	sink := NewSink(entries, nil, func() logs.Level { return logs.LevelDebug }, clock, nil)
	sink(logs.Entry{Time: time.Unix(5, 0), Level: logs.LevelDebug, Message: "debug"})
	sink(logs.Entry{Level: logs.LevelInfo, Message: "info"})
	if clock.calls != 1 || len(entries.items) != 2 || !entries.items[1].Time.Equal(clock.instant) {
		t.Errorf("clock calls = %d, entries = %+v, want both entries and one timestamp", clock.calls, entries.items)
	}
	sink = NewSink(entries, nil, nil, nil, nil)
	sink(logs.Entry{Level: logs.LevelDebug, Message: "filtered"})
	sink(logs.Entry{Level: logs.LevelInfo, Message: "accepted"})
	if len(entries.items) != 3 || entries.items[2].Message != "accepted" {
		t.Errorf("entries = %+v, want only the info entry added", entries.items)
	}
}

func TestSinkReportsInvalidEntriesAndAllowsNoReporter(t *testing.T) {
	entries := NewEntries()
	var failure error
	NewSink(entries, nil, nil, nil, func(err error) { failure = err })(logs.Entry{})
	if !errors.Is(failure, logs.ErrEmptyMessage) || len(entries.items) != 0 {
		t.Errorf("failure = %v, entries = %+v, want an empty-message error and no entry", failure, entries.items)
	}
	NewSink(nil, nil, nil, nil, nil)(logs.Entry{})
	NewSink(nil, nil, nil, nil, nil)(logs.Entry{Message: "valid"})
}
