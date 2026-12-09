package fetch

import (
	"context"
	"sync"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

// filesAtOnce is how many files up to note.BigFileLimit come at once; memoryBudget is how many bytes of them may be in
// memory at once, in memoryUnit steps, those on their way and those that wait for their writes. A bigger file comes
// alone, its parts several at once.
const (
	filesAtOnce  = 8
	memoryBudget = 64 << 20
	memoryUnit   = 1 << 20
)

// job is the fetch of one head: closed done once body or err is set, and the memory units it holds until its body is
// taken or dropped.
type job struct {
	head      note.Head
	done      chan struct{}
	body      transfer.Body
	err       error
	units     int
	isDone    bool
	isDropped bool
}

// queue brings the bodies of the heads of one page down. It starts the fetches in the order of the page, so the head
// the writes wait for is always on its way, and holds the memory of a fetched body until the writes take it or pass it.
type queue struct {
	mu     sync.Mutex
	jobs   map[string]*job
	memory chan struct{}
	cancel context.CancelFunc
	group  sync.WaitGroup
}

func startQueue(ctx context.Context, heads []note.Head, fetch func(context.Context, note.Head) (transfer.Body, error)) *queue {
	ctx, cancel := context.WithCancel(ctx)
	q := &queue{mu: sync.Mutex{}, jobs: make(map[string]*job, len(heads)), memory: make(chan struct{}, memoryBudget/memoryUnit), cancel: cancel, group: sync.WaitGroup{}}
	var small, big []*job
	for _, head := range heads {
		one := &job{head: head, done: make(chan struct{}), body: nil, err: nil, units: 0, isDone: false, isDropped: false}
		q.jobs[string(head.Stored.ID)] = one
		if head.Stored.Revision.BlobSize > note.BigFileLimit {
			big = append(big, one)
		} else {
			small = append(small, one)
		}
	}
	q.group.Go(func() { q.runSmall(ctx, small, fetch) })
	q.group.Go(func() {
		for _, one := range big {
			body, err := fetch(ctx, one.head)
			q.finish(one, body, err, 0)
		}
	})
	return q
}

// runSmall starts the fetches of the heads in order, filesAtOnce at once, each once the memory of its body is free.
func (q *queue) runSmall(ctx context.Context, jobs []*job, fetch func(context.Context, note.Head) (transfer.Body, error)) {
	slots := make(chan struct{}, filesAtOnce)
	for i, one := range jobs {
		units := getMemoryUnits(one.head)
		if !q.reserve(ctx, units, slots) {
			for _, rest := range jobs[i:] {
				q.finish(rest, nil, ctx.Err(), 0)
			}
			return
		}
		q.group.Go(func() {
			defer func() { <-slots }()
			body, err := fetch(ctx, one.head)
			if one.head.Meta.Size > note.SmallFileLimit {
				q.release(units)
				units = 0
			}
			q.finish(one, body, err, units)
		})
	}
}

// getMemoryUnits returns the memory units the fetch of a file up to note.BigFileLimit holds: its blob or its plain
// bytes, whichever is larger, and at most the whole budget.
func getMemoryUnits(head note.Head) int {
	size := max(checkedint.ClampUint64ToInt64(head.Stored.Revision.BlobSize), head.Meta.Size, 1)
	return int(min((size+memoryUnit-1)/memoryUnit, memoryBudget/memoryUnit))
}

// reserve takes the memory units and a slot of slots, or nothing once ctx ends.
func (q *queue) reserve(ctx context.Context, units int, slots chan struct{}) bool {
	for taken := range units {
		select {
		case q.memory <- struct{}{}:
		case <-ctx.Done():
			q.release(taken)
			return false
		}
	}
	select {
	case slots <- struct{}{}:
		return true
	case <-ctx.Done():
		q.release(units)
		return false
	}
}

func (q *queue) release(units int) {
	for range units {
		<-q.memory
	}
}

// finish keeps the body of the job and the memory units it holds until the body is taken or dropped; a dropped job
// frees them at once.
func (q *queue) finish(one *job, body transfer.Body, err error, units int) {
	q.mu.Lock()
	one.body, one.err, one.units, one.isDone = body, err, units, true
	close(one.done)
	isDropped := one.isDropped
	q.mu.Unlock()
	if isDropped {
		q.release(units)
	}
}

// take waits for the body fetched for the revision and frees its memory. isQueued is false for a revision the queue
// does not fetch.
func (q *queue) take(ctx context.Context, stored *note.StoredRevision) (transfer.Body, error, bool) {
	q.mu.Lock()
	one, isQueued := q.jobs[string(stored.ID)]
	if isQueued {
		delete(q.jobs, string(stored.ID))
	}
	q.mu.Unlock()
	if !isQueued {
		return nil, nil, false
	}
	select {
	case <-one.done:
	case <-ctx.Done():
		return nil, ctx.Err(), true
	}
	q.release(one.units)
	return one.body, one.err, true
}

// drop frees the body fetched for the revision, or marks it to be freed once its fetch ends.
func (q *queue) drop(stored *note.StoredRevision) {
	q.mu.Lock()
	one, isQueued := q.jobs[string(stored.ID)]
	if !isQueued {
		q.mu.Unlock()
		return
	}
	delete(q.jobs, string(stored.ID))
	one.isDropped = true
	units := 0
	if one.isDone {
		units = one.units
	}
	q.mu.Unlock()
	q.release(units)
}

// stop ends the fetches on their way and waits for them.
func (q *queue) stop() {
	q.cancel()
	q.group.Wait()
}
