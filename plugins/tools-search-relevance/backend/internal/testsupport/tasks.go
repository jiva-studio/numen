package testsupport

import (
	"context"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

// Tasks is the task list of the host. The other calls of the queue are not implemented.
type Tasks struct {
	host.Queue
	Shown []host.Task
}

func (t *Tasks) ReportTask(ctx context.Context, task host.Task) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	t.remove(task.ID)
	t.Shown = append(t.Shown, task)
	return nil
}

func (t *Tasks) FinishTask(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	t.remove(id)
	return nil
}

func (t *Tasks) remove(id string) {
	t.Shown = slices.DeleteFunc(t.Shown, func(task host.Task) bool { return task.ID == id })
}
