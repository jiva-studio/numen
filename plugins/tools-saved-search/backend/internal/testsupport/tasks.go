package testsupport

import (
	"context"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

// Tasks records the reports and the ends of the tasks of the plugin.
type Tasks struct {
	mu       sync.Mutex
	reports  []host.Task
	finished []string
}

func (t *Tasks) ReportTask(ctx context.Context, task host.Task) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.reports = append(t.reports, task)
	return nil
}

func (t *Tasks) FinishTask(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.finished = append(t.finished, id)
	return nil
}

// ListReports returns every report, in order.
func (t *Tasks) ListReports() []host.Task {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Clone(t.reports)
}

// ListFinished returns the ids of the finished tasks, in order.
func (t *Tasks) ListFinished() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Clone(t.finished)
}
