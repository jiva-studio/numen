package ensureindexed_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/work"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/ensureindexed"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const notInTheIndex = "the index does not contain this vault"

// windowTasks is the work list of a window.
type windowTasks struct {
	mu    sync.Mutex
	tasks map[string]work.Task
}

func (s *windowTasks) AddTask(task work.Task) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tasks == nil {
		s.tasks = map[string]work.Task{}
	}
	s.tasks[task.ID] = task
}

func (s *windowTasks) RemoveTask(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.tasks, id)
}

func (s *windowTasks) get(id string) (work.Task, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	task, isListed := s.tasks[id]
	return task, isListed
}

// vaultIndex reports whether the index has a note of any vault.
type vaultIndex struct {
	mu       sync.Mutex
	hasVault bool
}

func (h *vaultIndex) Has(context.Context, domain.VaultID) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.hasVault, nil
}

func (h *vaultIndex) set(hasVault bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.hasVault = hasVault
}

func TestAWindowWithoutAnIndexReportsTheVaultAsNotInTheIndex(t *testing.T) {
	var ensure *ensureindexed.Ensure

	state, err := ensure.Execute(t.Context(), getUnreadVault())

	if err != nil || state != (plugin.IndexState{Status: plugin.IndexFailed, Reason: notInTheIndex}) {
		t.Fatalf("state %+v, err %v, want failed: %s", state, err, notInTheIndex)
	}
}

func TestAWindowThatIndexesNothingReportsWhetherTheIndexHasTheVault(t *testing.T) {
	for name, test := range map[string]struct {
		hasVault bool
		want     plugin.IndexState
	}{
		"in index":     {true, plugin.IndexState{Status: plugin.Indexed}},
		"not in index": {false, plugin.IndexState{Status: plugin.IndexFailed, Reason: notInTheIndex}},
	} {
		t.Run(name, func(t *testing.T) {
			ensure := ensureindexed.New(ensureindexed.NewRuns(t.Context(), nil), &vaultIndex{hasVault: test.hasVault}, &windowTasks{}, &ensureindexed.Changes{})

			state, err := ensure.Execute(t.Context(), getUnreadVault())

			if err != nil || state != test.want {
				t.Fatalf("state %+v, err %v, want %+v", state, err, test.want)
			}
		})
	}
}

func TestAVaultIsReportedIndexingUntilItsIndexingEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		index := &vaultIndex{}
		read := func(context.Context, domain.Vault) error {
			<-release
			index.set(true)
			return nil
		}
		tasks := &windowTasks{}
		ensure := ensureindexed.New(ensureindexed.NewRuns(t.Context(), read), index, tasks, &ensureindexed.Changes{})

		for range 2 {
			if state, err := ensure.Execute(t.Context(), getUnreadVault()); err != nil || state.Status != plugin.Indexing {
				t.Fatalf("state %+v, err %v while the vault is indexed, want indexing", state, err)
			}
		}
		synctest.Wait()
		if task, isListed := tasks.get("indexing\tunread"); !isListed || task.About != "Sanskrit" || !task.IsUserStarted {
			t.Errorf("task %+v listed %v, want the user-started indexing of Sanskrit", task, isListed)
		}

		close(release)
		synctest.Wait()

		if state, err := ensure.Execute(t.Context(), getUnreadVault()); err != nil || state.Status != plugin.Indexed {
			t.Errorf("state %+v, err %v after the indexing, want indexed", state, err)
		}
		if task, isListed := tasks.get("indexing\tunread"); isListed {
			t.Errorf("task %+v is listed after the indexing ended", task)
		}
	})
}

func TestClosingTheWindowEndsTheIndexingOfItsVault(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		window, closeWindow := context.WithCancel(t.Context())
		read := func(ctx context.Context, _ domain.Vault) error {
			<-ctx.Done()
			return ctx.Err()
		}
		tasks := &windowTasks{}
		ensure := ensureindexed.New(ensureindexed.NewRuns(window, read), &vaultIndex{}, tasks, &ensureindexed.Changes{})

		if state, err := ensure.Execute(t.Context(), getUnreadVault()); err != nil || state.Status != plugin.Indexing {
			t.Fatalf("state %+v, err %v, want indexing", state, err)
		}
		closeWindow()
		synctest.Wait()

		if task, isListed := tasks.get("indexing\tunread"); !isListed || task.Error != "task.indexVault.failed" || !errors.Is(task.Cause, context.Canceled) {
			t.Errorf("task %+v listed %v, want the indexing ended by the closed window", task, isListed)
		}
	})
}

// reportingTasks holds the report of a failed indexing until it is released, as a write to the log on a slow disk does.
type reportingTasks struct {
	windowTasks
	release chan struct{}
}

func (s *reportingTasks) AddTask(task work.Task) {
	if task.Error != "" {
		<-s.release
	}
	s.windowTasks.AddTask(task)
}

func TestClosingTheRunsWaitsForTheReportOfAnEndedIndexing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		window, closeWindow := context.WithCancel(t.Context())
		read := func(ctx context.Context, _ domain.Vault) error {
			<-ctx.Done()
			return ctx.Err()
		}
		tasks := &reportingTasks{release: make(chan struct{})}
		runs := ensureindexed.NewRuns(window, read)
		ensure := ensureindexed.New(runs, &vaultIndex{}, tasks, &ensureindexed.Changes{})
		if _, err := ensure.Execute(t.Context(), getUnreadVault()); err != nil {
			t.Fatal(err)
		}
		closeWindow()

		closed := make(chan struct{})
		go func() {
			runs.CloseAndWait()
			close(closed)
		}()
		synctest.Wait()
		select {
		case <-closed:
			t.Error("the runs closed before the ended indexing was reported")
		default:
		}

		close(tasks.release)
		<-closed
		if _, isListed := tasks.get("indexing\tunread"); !isListed {
			t.Error("the runs closed without the report of the ended indexing")
		}
	})
}

func TestClosedRunsStartNoIndexing(t *testing.T) {
	runs := ensureindexed.NewRuns(t.Context(), func(context.Context, domain.Vault) error {
		t.Error("a vault was indexed after the runs closed")
		return nil
	})
	ensure := ensureindexed.New(runs, &vaultIndex{}, &windowTasks{}, &ensureindexed.Changes{})
	runs.CloseAndWait()

	state, err := ensure.Execute(t.Context(), getUnreadVault())

	if err != nil || state != (plugin.IndexState{Status: plugin.IndexFailed, Reason: "the window is closing"}) {
		t.Errorf("state %+v, err %v, want failed because the window is closing", state, err)
	}
}
