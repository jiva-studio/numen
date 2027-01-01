package refresh

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/domain/resultcache"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/ports"
)

// A vault has one refresh task. An interactive run can repair a failed search between batches.
type refreshTasks struct {
	mu     sync.Mutex
	host   ports.Tasks
	vaults map[domain.VaultID]*refreshTask
}

type refreshTask struct {
	task      host.Task
	failed    map[string]bool
	isRunning bool
	reportErr error
}

func (t *refreshTasks) start(ctx context.Context, vault domain.VaultID, count int) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	state := t.vaults[vault]
	if state == nil {
		state = &refreshTask{task: host.Task{}, failed: make(map[string]bool), isRunning: false, reportErr: nil}
		t.vaults[vault] = state
	}
	state.isRunning, state.reportErr = true, nil
	state.task = host.Task{
		ID: "saved-search-refresh:" + string(vault), Title: taskTitle, Unit: host.UnitThings, TotalCount: int64(count),
	}
	return t.host.ReportTask(ctx, state.task)
}

func (t *refreshTasks) advance(ctx context.Context, vault domain.VaultID) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if state := t.vaults[vault]; state != nil && ctx.Err() == nil {
		t.reportProgress(ctx, state)
	}
}

func (t *refreshTasks) report(ctx context.Context, vault domain.VaultID, path string, record resultcache.Record, failure error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	state := t.vaults[vault]
	if state == nil || ctx.Err() != nil || errors.Is(failure, context.Canceled) {
		return
	}
	switch {
	case errors.Is(failure, host.ErrNotExist):
		delete(state.failed, path)
	case failure != nil || record.Failure != "":
		state.failed[path] = true
	default:
		delete(state.failed, path)
	}
	t.reportProgress(ctx, state)
}

func (t *refreshTasks) reportProgress(ctx context.Context, state *refreshTask) {
	state.task.CompletedCount++
	state.reportErr = errors.Join(state.reportErr, t.host.ReportTask(ctx, state.task))
}

func (t *refreshTasks) finish(ctx context.Context, vault domain.VaultID) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	state := t.vaults[vault]
	state.isRunning = false
	return errors.Join(state.reportErr, t.publish(ctx, vault, state))
}

func (t *refreshTasks) clear(ctx context.Context, vault domain.VaultID, path string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	state := t.vaults[vault]
	if state == nil || !state.failed[path] {
		return nil
	}
	delete(state.failed, path)
	return t.publish(ctx, vault, state)
}

func (t *refreshTasks) clearRemovedSearches(ctx context.Context, vault domain.VaultID, searches []search) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	state := t.vaults[vault]
	if state == nil {
		return nil
	}
	present := make(map[string]bool, len(searches))
	for _, one := range searches {
		present[one.path] = true
	}
	before := len(state.failed)
	maps.DeleteFunc(state.failed, func(path string, _ bool) bool { return !present[path] })
	if len(state.failed) == before {
		return nil
	}
	return t.publish(ctx, vault, state)
}

func (t *refreshTasks) publish(ctx context.Context, vault domain.VaultID, state *refreshTask) error {
	if state.isRunning {
		return nil
	}
	if len(state.failed) == 0 {
		if err := t.host.FinishTask(ctx, state.task.ID); err != nil {
			return err
		}
		delete(t.vaults, vault)
		return nil
	}
	state.task.FailureReason = "error.notRefreshed"
	state.task.Params = map[string]string{"paths": strings.Join(slices.Sorted(maps.Keys(state.failed)), ", ")}
	return t.host.ReportTask(ctx, state.task)
}
