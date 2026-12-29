// Package testsupport holds the stubs of the host the tests of the plugin are built with. Like every call to the
// host, a call with a canceled context returns the error of the context.
package testsupport

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

// Queue gives every work its turn at once and records the works, the released turns, the reports of the tasks and
// the ids of the finished ones. EnqueueErr, ReleaseErr and FinishErr end the calls. ReportErr ends the report with
// the number ReportErrAt, counted from 1, and every report when the number is zero.
type Queue struct {
	Works       []host.Work
	Releases    int
	Reports     []host.Task
	Finished    []string
	EnqueueErr  error
	ReleaseErr  error
	ReportErr   error
	ReportErrAt int
	FinishErr   error
}

func (q *Queue) EnqueueWork(ctx context.Context, work host.Work) (host.Turn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if q.EnqueueErr != nil {
		return nil, q.EnqueueErr
	}
	q.Works = append(q.Works, work)
	return turn{queue: q}, nil
}

func (q *Queue) ReportTask(ctx context.Context, task host.Task) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	q.Reports = append(q.Reports, task)
	if q.ReportErr != nil && (q.ReportErrAt == 0 || len(q.Reports) == q.ReportErrAt) {
		return q.ReportErr
	}
	return nil
}

func (q *Queue) FinishTask(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	q.Finished = append(q.Finished, id)
	return q.FinishErr
}

type turn struct {
	queue *Queue
}

func (t turn) Release() error {
	t.queue.Releases++
	return t.queue.ReleaseErr
}

func (t turn) WatchWaiting() <-chan struct{} { return nil }
