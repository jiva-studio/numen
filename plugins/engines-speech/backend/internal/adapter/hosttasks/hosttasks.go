// Package hosttasks shows the transcriptions as tasks in the queue of the host.
package hosttasks

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
)

const (
	titleTranscribing = "Transcribing a recording"
	titleWaiting      = "Waiting for the speech model"
)

// Tasks shows each job as one task.
type Tasks struct {
	queue  host.Queue
	report func(what string, err error)
}

// New returns the tasks of the queue. report receives the failures to show one.
func New(queue host.Queue, report func(what string, err error)) Tasks {
	return Tasks{queue: queue, report: report}
}

// Start shows a job that begins, and fails where the host does not take it.
func (t Tasks) Start(ctx context.Context, job ports.Job) error {
	return t.queue.ReportTask(ctx, newTask(job, titleTranscribing))
}

// ShowQueued shows that the job waits for its turn.
func (t Tasks) ShowQueued(ctx context.Context, job ports.Job) {
	t.show(ctx, newTask(job, titleTranscribing))
}

// ShowDownload shows that the job waits for its model.
func (t Tasks) ShowDownload(ctx context.Context, job ports.Job) {
	t.show(ctx, newTask(job, titleWaiting))
}

// ShowProgress shows how many milliseconds of the recording are transcribed.
func (t Tasks) ShowProgress(ctx context.Context, job ports.Job, reached, length int) {
	task := newTask(job, titleTranscribing)
	task.CompletedCount, task.TotalCount, task.Unit = int64(reached/1000), int64(length/1000), host.UnitSeconds
	t.show(ctx, task)
}

// Fail keeps the task of the job with the reason it failed.
func (t Tasks) Fail(ctx context.Context, job ports.Job, reason error) {
	task := newTask(job, titleTranscribing)
	task.FailureReason = reason.Error()
	t.show(ctx, task)
}

// Finish ends the task of the job.
func (t Tasks) Finish(ctx context.Context, job ports.Job) {
	if err := t.queue.FinishTask(ctx, job.GetTaskID()); err != nil {
		t.report("finish the task of "+job.Path, err)
	}
}

func (t Tasks) show(ctx context.Context, task host.Task) {
	if err := t.queue.ReportTask(ctx, task); err != nil && ctx.Err() == nil {
		t.report("show the task "+task.ID, err)
	}
}

func newTask(job ports.Job, title string) host.Task {
	return host.Task{
		ID: job.GetTaskID(), Title: title, Detail: job.Path, IsUserStarted: job.Origin != ports.Automatic,
		CompletedCount: 0, TotalCount: 0, Unit: host.UnitThings, FailureReason: "",
	}
}
