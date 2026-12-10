package fetch

import (
	"context"
	"runtime"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

type payload struct{ bytes [4096]byte }

// startFullQueue starts a queue over three heads that each take the whole memory budget, so the third waits for memory
// while the queue still lists the first. The body of the first holds a payload whose collection closes the returned
// channel.
func startFullQueue(t *testing.T) (*queue, []note.Head, chan struct{}) {
	t.Helper()
	heads := make([]note.Head, 3)
	for i := range heads {
		heads[i] = note.Head{Stored: &note.StoredRevision{Revision: &note.Revision{BlobSize: note.BigFileLimit}, ID: []byte{byte(i + 1)}, Seq: 0}, Meta: note.Meta{Size: 1}}
	}
	collected := make(chan struct{})
	q := startQueue(t.Context(), heads, func(_ context.Context, head note.Head) (transfer.Body, error) {
		if head.Stored.ID[0] != 1 {
			return func(context.Context, *domain.FileStat) error { return nil }, nil
		}
		kept := &payload{}
		runtime.AddCleanup(kept, func(done chan struct{}) { close(done) }, collected)
		return func(context.Context, *domain.FileStat) error { _ = kept.bytes[0]; return nil }, nil
	})
	t.Cleanup(q.stop)
	return q, heads, collected
}

func waitForCollection(t *testing.T, collected chan struct{}) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		runtime.GC()
		select {
		case <-collected:
			return
		case <-deadline:
			t.Fatal("the queue keeps the body of a head the writes are done with while the rest of the page comes")
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestQueue_TakenBody_IsNotKeptByTheQueue(t *testing.T) {
	q, heads, collected := startFullQueue(t)

	body, err, isQueued := q.take(t.Context(), heads[0].Stored)
	if err != nil || !isQueued || body == nil {
		t.Fatalf("take = %v, %v, want the body", err, isQueued)
	}
	if err := body(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	body = nil
	_ = body

	waitForCollection(t, collected)
}

func TestQueue_DroppedBody_IsNotKeptByTheQueue(t *testing.T) {
	q, heads, collected := startFullQueue(t)
	q.mu.Lock()
	first := q.jobs[string(heads[0].Stored.ID)]
	q.mu.Unlock()
	<-first.done

	q.drop(heads[0].Stored)

	waitForCollection(t, collected)
}
