package testsupport

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

// Tasks records the reports of the tasks and the deadline of each call.
type Tasks struct {
	*callErrors
	mu        sync.Mutex
	shown     []host.Task
	deadlines []time.Time
}

func NewTasks() *Tasks {
	return &Tasks{callErrors: newCallErrors(), mu: sync.Mutex{}, shown: nil, deadlines: nil}
}

// ListTasks returns the last report of each task that is not finished.
func (q *Tasks) ListTasks() []host.Task {
	q.mu.Lock()
	defer q.mu.Unlock()
	return slices.Clone(q.shown)
}

// ListDeadlines returns the deadline of each call in order, zero for a call without one.
func (q *Tasks) ListDeadlines() []time.Time {
	q.mu.Lock()
	defer q.mu.Unlock()
	return slices.Clone(q.deadlines)
}

func (q *Tasks) recordDeadline(ctx context.Context) {
	q.mu.Lock()
	defer q.mu.Unlock()
	deadline, _ := ctx.Deadline()
	q.deadlines = append(q.deadlines, deadline)
}

// ReportTask keeps the task. The error of "ReportTask failure" is returned for a task that failed.
func (q *Tasks) ReportTask(ctx context.Context, task host.Task) error {
	q.recordDeadline(ctx)
	kind := ""
	if task.FailureReason != "" {
		kind = "failure"
	}
	if err := q.check(ctx, "ReportTask", kind); err != nil {
		return err
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if at := slices.IndexFunc(q.shown, func(one host.Task) bool { return one.ID == task.ID }); at >= 0 {
		q.shown[at] = task
	} else {
		q.shown = append(q.shown, task)
	}
	return nil
}

func (q *Tasks) FinishTask(ctx context.Context, id string) error {
	q.recordDeadline(ctx)
	if err := q.check(ctx, "FinishTask", id); err != nil {
		return err
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.shown = slices.DeleteFunc(q.shown, func(one host.Task) bool { return one.ID == id })
	return nil
}
