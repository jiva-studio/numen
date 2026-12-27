package fetch

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

const mebibyte = 1 << 20

// server answers the fetches of the queue at once, or once gate closes when gate is set.
type server struct {
	mu      sync.Mutex
	fetched []string
	gate    chan struct{}
}

func (s *server) fetch(_ context.Context, head note.Head) (transfer.Body, error) {
	s.mu.Lock()
	s.fetched = append(s.fetched, string(head.Stored.ID))
	s.mu.Unlock()
	if s.gate != nil {
		<-s.gate
	}
	return func(context.Context, string, *domain.FileStat) error { return nil }, nil
}

func (s *server) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.fetched)
}

func (s *server) has(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Contains(s.fetched, id)
}

func addHeads(heads []note.Head, n int, blobSize uint64, size int64) []note.Head {
	for range n {
		id := fmt.Sprintf("rev-%d", len(heads)+1)
		heads = append(heads, note.Head{Stored: &note.StoredRevision{ID: []byte(id), Revision: &note.Revision{BlobSize: blobSize}}, Meta: note.Meta{Size: size}})
	}
	return heads
}

func getJob(q *queue, head note.Head) *job {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.jobs[string(head.Stored.ID)]
}

func isClosed(done chan struct{}) bool {
	select {
	case <-done:
		return true
	default:
		return false
	}
}

func takeAll(t *testing.T, q *queue, heads []note.Head) {
	t.Helper()
	for _, head := range heads {
		if _, err, isQueued := q.take(t.Context(), head.Stored); (err != nil && !errors.Is(err, context.Canceled)) || !isQueued {
			t.Fatalf("take %s = (%v, queued %v), want the body or the cancel", head.Stored.ID, err, isQueued)
		}
	}
}

func TestQueue_FetchesEightFilesAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		remote := &server{gate: make(chan struct{})}
		q := startQueue(t.Context(), addHeads(nil, 9, 10, 10), remote.fetch)
		defer q.stop()

		synctest.Wait()
		if got := remote.count(); got != 8 {
			t.Errorf("fetches on their way = %d, want 8", got)
		}
		close(remote.gate)
		synctest.Wait()
		if got := remote.count(); got != 9 {
			t.Errorf("fetches once the first are done = %d, want 9", got)
		}
	})
}

func TestQueue_KeepsSixtyFourMebibytesOfFetchedNotesInMemory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		remote := &server{}
		heads := addHeads(nil, 66, mebibyte, mebibyte)
		heads = addHeads(heads, 1, note.BigFileLimit, 1)
		heads = addHeads(heads, 2, note.BigFileLimit+1, note.BigFileLimit+1)
		q := startQueue(t.Context(), heads, remote.fetch)
		defer q.stop()

		synctest.Wait()

		if got := remote.count(); got != 66 {
			t.Errorf("fetched = %d, want 64 notes of a mebibyte and the two files over the big limit", got)
		}
		if !remote.has("rev-64") || remote.has("rev-65") || remote.has("rev-67") || !remote.has("rev-68") || !remote.has("rev-69") {
			t.Errorf("fetched = %v, want rev-1 to rev-64, rev-68 and rev-69", remote.fetched)
		}
	})
}

func TestQueue_CountsTheMemoryOfANoteInWholeMebibytes(t *testing.T) {
	tests := []struct {
		name      string
		blobSize  uint64
		size      int64
		isFetched int
	}{
		{name: "a mebibyte and a byte", blobSize: mebibyte + 1, size: mebibyte + 1, isFetched: 32},
		{name: "an empty note", blobSize: 0, size: 0, isFetched: 64},
		{name: "four mebibytes", blobSize: note.SmallFileLimit, size: note.SmallFileLimit, isFetched: 16},
		{name: "five mebibytes, freed once fetched", blobSize: 5 * mebibyte, size: 5 * mebibyte, isFetched: 70},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				remote := &server{}
				q := startQueue(t.Context(), addHeads(nil, 70, tt.blobSize, tt.size), remote.fetch)
				defer q.stop()

				synctest.Wait()

				if got := remote.count(); got != tt.isFetched {
					t.Errorf("fetched = %d, want %d", got, tt.isFetched)
				}
			})
		})
	}
}

func TestQueue_ReservesAtMostTheBudgetForOneNote(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		remote := &server{}
		q := startQueue(t.Context(), addHeads(nil, 1, mebibyte, 100*mebibyte), remote.fetch)
		defer q.stop()

		synctest.Wait()

		if got := remote.count(); got != 1 {
			t.Errorf("fetched = %d, want the note whose plain size is over the budget", got)
		}
	})
}

func TestQueue_StopEndsTheHeadsLeftWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		remote := &server{}
		heads := addHeads(nil, 70, mebibyte, mebibyte)
		q := startQueue(t.Context(), heads, remote.fetch)
		synctest.Wait()
		waiting := make([]*job, 0, 6)
		for _, head := range heads[64:] {
			waiting = append(waiting, getJob(q, head))
		}

		q.stop()

		for i, one := range waiting {
			if !isClosed(one.done) || !errors.Is(one.err, context.Canceled) {
				t.Errorf("head %d left waiting: done %v, err %v, want done with the cancel", 65+i, isClosed(one.done), one.err)
			}
		}
		takeAll(t, q, heads)
		if got := len(q.memory); got != 0 {
			t.Errorf("memory held once every body is taken = %d units, want 0", got)
		}
	})
}

func TestQueue_StopFreesTheMemoryOfANoteHalfReserved(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		remote := &server{}
		heads := addHeads(nil, 60, mebibyte, mebibyte)
		heads = addHeads(heads, 1, 10*mebibyte, 10*mebibyte)
		q := startQueue(t.Context(), heads, remote.fetch)
		synctest.Wait()
		if got := len(q.memory); got != 64 {
			t.Fatalf("memory held = %d units, want the whole budget", got)
		}

		q.stop()

		if got := len(q.memory); got != 60 {
			t.Errorf("memory held after the stop = %d units, want the 60 of the fetched notes", got)
		}
	})
}

func TestQueue_StopFreesTheMemoryOfANoteWaitingForItsTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		remote := &server{gate: make(chan struct{})}
		heads := addHeads(nil, 9, 10, 10)
		q := startQueue(t.Context(), heads, remote.fetch)
		synctest.Wait()
		last := getJob(q, heads[8])

		q.cancel()
		synctest.Wait()

		if got := len(q.memory); got != 8 {
			t.Errorf("memory held = %d units, want the 8 of the notes on their way", got)
		}
		if !isClosed(last.done) || !errors.Is(last.err, context.Canceled) {
			t.Errorf("the ninth note: done %v, err %v, want done with the cancel", isClosed(last.done), last.err)
		}
		close(remote.gate)
		q.stop()
		if got := remote.count(); got != 8 {
			t.Errorf("fetched = %d, want 8", got)
		}
	})
}

func TestQueue_TakeFreesTheMemoryOfTheBody(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		remote := &server{}
		heads := addHeads(nil, 3, mebibyte+1, mebibyte+1)
		q := startQueue(t.Context(), heads, remote.fetch)
		defer q.stop()
		synctest.Wait()

		takeAll(t, q, heads[:1])

		if got := len(q.memory); got != 4 {
			t.Errorf("memory held = %d units, want 4 for the two notes not taken", got)
		}
	})
}

func TestQueue_DropFreesTheMemoryOfAFetchedNote(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		remote := &server{}
		heads := addHeads(nil, 2, mebibyte+1, mebibyte+1)
		q := startQueue(t.Context(), heads, remote.fetch)
		defer q.stop()
		synctest.Wait()

		q.drop(heads[0].Stored)

		if got := len(q.memory); got != 2 {
			t.Errorf("memory held = %d units, want 2 for the note not dropped", got)
		}
		if _, err, isQueued := q.take(t.Context(), heads[0].Stored); err != nil || isQueued {
			t.Errorf("take of the dropped note = (%v, queued %v), want (nil, false)", err, isQueued)
		}
	})
}

func TestQueue_DropFreesTheMemoryOfANoteOnItsWay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		remote := &server{gate: make(chan struct{})}
		heads := addHeads(nil, 1, mebibyte+1, mebibyte+1)
		q := startQueue(t.Context(), heads, remote.fetch)
		defer q.stop()
		synctest.Wait()
		one := getJob(q, heads[0])

		q.drop(heads[0].Stored)

		if got := len(q.memory); got != 2 {
			t.Errorf("memory held while the note is on its way = %d units, want 2", got)
		}
		close(remote.gate)
		synctest.Wait()
		if got := len(q.memory); got != 0 {
			t.Errorf("memory held once the dropped note came = %d units, want 0", got)
		}
		q.mu.Lock()
		hasBody := one.body != nil
		q.mu.Unlock()
		if hasBody {
			t.Error("the queue keeps the body of the dropped note")
		}
	})
}

func TestQueue_TakeReturnsTheBodiesWithNoMemoryReserved(t *testing.T) {
	tests := []struct {
		name     string
		blobSize uint64
		size     int64
	}{
		{name: "a note over the big-file limit", blobSize: note.BigFileLimit + 1, size: note.BigFileLimit + 1},
		{name: "a note over the small-file limit", blobSize: 5 * mebibyte, size: 5 * mebibyte},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				remote := &server{}
				heads := addHeads(nil, 1, tt.blobSize, tt.size)
				q := startQueue(t.Context(), heads, remote.fetch)
				defer q.stop()
				synctest.Wait()

				body, err, isQueued := q.take(t.Context(), heads[0].Stored)

				if body == nil || err != nil || !isQueued {
					t.Fatalf("take = (body %v, %v, queued %v), want the body", body != nil, err, isQueued)
				}
				if got := len(q.memory); got != 0 {
					t.Errorf("memory held = %d units, want 0", got)
				}
			})
		})
	}
}
