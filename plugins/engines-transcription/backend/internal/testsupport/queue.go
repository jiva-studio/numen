package testsupport

import (
	"context"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

// Queue gives every work its turn at once, unless it is held, and records the works, the released turns and the
// reports of the tasks. A held work is notified that it waits. The error of "Release" is returned by the release of a turn.
type Queue struct {
	*callErrors
	mu       sync.Mutex
	held     chan struct{}
	waiting  chan struct{}
	works    []host.Work
	releases int
	reports  []host.Task
	shown    []host.Task
}

func NewQueue() *Queue {
	return &Queue{callErrors: newCallErrors(), mu: sync.Mutex{}, held: nil, waiting: make(chan struct{}), works: nil, releases: 0, reports: nil, shown: nil}
}

// Hold makes the works that come wait for their turn until the function it returns is called.
func (q *Queue) Hold() func() {
	q.mu.Lock()
	defer q.mu.Unlock()
	held := make(chan struct{})
	q.held = held
	return func() { close(held) }
}

// SetContended makes every turn report that other work waits for the queue.
func (q *Queue) SetContended() { close(q.waiting) }

// ListWorks returns the works that got a turn, and the number of the turns released.
func (q *Queue) ListWorks() ([]host.Work, int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return slices.Clone(q.works), q.releases
}

// ListReports returns every report of a task, in order.
func (q *Queue) ListReports() []host.Task {
	q.mu.Lock()
	defer q.mu.Unlock()
	return slices.Clone(q.reports)
}

// ListTasks returns the last report of each task that is not finished.
func (q *Queue) ListTasks() []host.Task {
	q.mu.Lock()
	defer q.mu.Unlock()
	return slices.Clone(q.shown)
}

func (q *Queue) EnqueueWork(ctx context.Context, work host.Work) (host.Turn, error) {
	if err := q.check(ctx, "EnqueueWork", ""); err != nil {
		return nil, err
	}
	if err := q.waitForTurn(ctx, work); err != nil {
		return nil, err
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.works = append(q.works, work)
	return turn{queue: q}, nil
}

func (q *Queue) waitForTurn(ctx context.Context, work host.Work) error {
	q.mu.Lock()
	held := q.held
	q.mu.Unlock()
	if held == nil {
		return nil
	}
	work.NotifyWaiting()
	select {
	case <-held:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (q *Queue) ReportTask(ctx context.Context, task host.Task) error {
	if err := q.check(ctx, "ReportTask", task.ID); err != nil {
		return err
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.reports = append(q.reports, task)
	if at := slices.IndexFunc(q.shown, func(one host.Task) bool { return one.ID == task.ID }); at >= 0 {
		q.shown[at] = task
	} else {
		q.shown = append(q.shown, task)
	}
	return nil
}

func (q *Queue) FinishTask(ctx context.Context, id string) error {
	if err := q.check(ctx, "FinishTask", id); err != nil {
		return err
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.shown = slices.DeleteFunc(q.shown, func(one host.Task) bool { return one.ID == id })
	return nil
}

type turn struct {
	queue *Queue
}

func (t turn) Release() error {
	t.queue.mu.Lock()
	t.queue.releases++
	t.queue.mu.Unlock()
	return t.queue.getError("Release", "")
}

func (t turn) WatchWaiting() <-chan struct{} { return t.queue.waiting }
