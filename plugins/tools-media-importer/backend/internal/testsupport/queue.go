package testsupport

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

// Deadline is how long a test waits for a task to end before it fails.
const Deadline = 30 * time.Second

// Queue gives every work its turn at once and records the works, the released turns and the reports of the tasks. A
// task ends when it is finished or reported with a failure. The error of "Release" is returned by the release of a turn.
type Queue struct {
	*callErrors
	mu       sync.Mutex
	works    []host.Work
	releases int
	reports  []host.Task
	shown    []host.Task
	ended    map[string]int
	awaited  map[string]int
	changed  chan struct{}
}

func NewQueue() *Queue {
	return &Queue{
		callErrors: newCallErrors(), mu: sync.Mutex{}, works: nil, releases: 0, reports: nil, shown: nil,
		ended: map[string]int{}, awaited: map[string]int{}, changed: make(chan struct{}),
	}
}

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
	q.mu.Lock()
	defer q.mu.Unlock()
	q.works = append(q.works, work)
	return turn{queue: q}, nil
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
	if task.FailureReason != "" {
		q.addEnd(task.ID)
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
	q.addEnd(id)
	return nil
}

func (q *Queue) addEnd(id string) {
	q.ended[id]++
	close(q.changed)
	q.changed = make(chan struct{})
}

// WaitForEnd waits for the next end of the task that no earlier call waited for, and fails the test when it does not
// come within Deadline.
func (q *Queue) WaitForEnd(tb testing.TB, id string) {
	tb.Helper()
	deadline := time.NewTimer(Deadline)
	defer deadline.Stop()
	for {
		changed, isEnded := q.takeEnd(id)
		if isEnded {
			return
		}
		select {
		case <-changed:
		case <-deadline.C:
			tb.Fatalf("the task %s did not end within %v; the tasks shown are %+v", id, Deadline, q.ListTasks())
		}
	}
}

func (q *Queue) takeEnd(id string) (<-chan struct{}, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.ended[id] == q.awaited[id] {
		return q.changed, false
	}
	q.awaited[id]++
	return q.changed, true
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

func (t turn) WatchWaiting() <-chan struct{} { return nil }
