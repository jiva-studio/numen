package ensureindexed_test

import (
	"context"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/work"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/ensureindexed"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const notInTheIndex = "the index does not contain this vault"

// shownTasks is the work list of a window.
type shownTasks struct {
	mu    sync.Mutex
	tasks map[string]work.Task
}

func (s *shownTasks) AddTask(task work.Task) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tasks == nil {
		s.tasks = map[string]work.Task{}
	}
	s.tasks[task.ID] = task
}

func (s *shownTasks) RemoveTask(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.tasks, id)
}

func (s *shownTasks) get(id string) (work.Task, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	task, isShown := s.tasks[id]
	return task, isShown
}

// indexHolds reports whether the index has a note of any vault.
type indexHolds struct {
	mu    sync.Mutex
	holds bool
}

func (h *indexHolds) Has(context.Context, domain.VaultID) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.holds, nil
}

func (h *indexHolds) set(holds bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.holds = holds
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
		holds bool
		want  plugin.IndexState
	}{
		"held":     {true, plugin.IndexState{Status: plugin.Indexed}},
		"not held": {false, plugin.IndexState{Status: plugin.IndexFailed, Reason: notInTheIndex}},
	} {
		t.Run(name, func(t *testing.T) {
			ensure := ensureindexed.New(ensureindexed.NewRuns(t.Context(), nil), &indexHolds{holds: test.holds}, &shownTasks{}, &ensureindexed.Changes{})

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
		index := &indexHolds{}
		read := func(context.Context, domain.Vault) error {
			<-release
			index.set(true)
			return nil
		}
		tasks := &shownTasks{}
		ensure := ensureindexed.New(ensureindexed.NewRuns(t.Context(), read), index, tasks, &ensureindexed.Changes{})

		for range 2 {
			if state, err := ensure.Execute(t.Context(), getUnreadVault()); err != nil || state.Status != plugin.Indexing {
				t.Fatalf("state %+v, err %v while the vault is indexed, want indexing", state, err)
			}
		}
		synctest.Wait()
		if task, isShown := tasks.get("indexing\tunread"); !isShown || task.About != "Sanskrit" || !task.IsUserStarted {
			t.Errorf("task %+v shown %v, want the user-started indexing of Sanskrit", task, isShown)
		}

		close(release)
		synctest.Wait()

		if state, err := ensure.Execute(t.Context(), getUnreadVault()); err != nil || state.Status != plugin.Indexed {
			t.Errorf("state %+v, err %v after the indexing, want indexed", state, err)
		}
		if task, isShown := tasks.get("indexing\tunread"); isShown {
			t.Errorf("task %+v is shown after the indexing ended", task)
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
		tasks := &shownTasks{}
		ensure := ensureindexed.New(ensureindexed.NewRuns(window, read), &indexHolds{}, tasks, &ensureindexed.Changes{})

		if state, err := ensure.Execute(t.Context(), getUnreadVault()); err != nil || state.Status != plugin.Indexing {
			t.Fatalf("state %+v, err %v, want indexing", state, err)
		}
		closeWindow()
		synctest.Wait()

		if task, isShown := tasks.get("indexing\tunread"); !isShown || task.Error != context.Canceled.Error() {
			t.Errorf("task %+v shown %v, want the indexing ended by the closed window", task, isShown)
		}
	})
}
