package refresh

import (
	"context"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/domain/resultcache"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/ports"
)

// interactiveLock waits for the interactive runs of a vault on their way and holds the vault for one.
type interactiveLock interface {
	lockInteractive(ctx context.Context, vault domain.VaultID) (func(), error)
}

// interactiveWatch tells the watches of a note that a run or a check of it starts and ends, and reports whether a
// tab of it is open.
type interactiveWatch interface {
	runWatch
	isWatched(key watchKey) bool
}

// interactiveEdit starts the check or run of the latest edit of a note, which cancels the one before it.
type interactiveEdit interface {
	start(ctx context.Context, key watchKey, isRun bool) (context.Context, func())
}

// interactiveRun runs one saved search and its search on the core.
type interactiveRun interface {
	run(ctx context.Context, one job) (resultcache.Record, error)
	runBegun(ctx context.Context, one job) (resultcache.Record, error)
	runSearch(ctx context.Context, search ports.Search, start host.SearchStart) (found, error)
	findFileName(ctx context.Context, one job) string
}

// Interactive runs one saved search at once, or checks a query, for the tab of a note, its edits and the
// agent tools. Its searches are interactive and go before the searches of a batch of the vault that wait.
type Interactive struct {
	open        func(id domain.VaultID) Vault
	log         ports.Log
	getSettings func() Settings
	clock       ports.Clock
	started     *sync.WaitGroup
	locks       interactiveLock
	watches     interactiveWatch
	edits       interactiveEdit
	runs        interactiveRun
}

// RunNow runs one saved search at once, whatever its marks, before the searches of a batch of the vault
// that wait, and after the interactive runs of the vault on their way. Its search is interactive and the
// core shows it as a task. The note is running from the call, the wait for the runs on their way included.
func (i *Interactive) RunNow(ctx context.Context, vault domain.VaultID, notePath string) (resultcache.Record, error) {
	i.watches.begin(watchKey{vault: vault, path: notePath})
	return i.runNowBegun(ctx, vault, notePath)
}

func (i *Interactive) runNowBegun(ctx context.Context, vault domain.VaultID, notePath string) (resultcache.Record, error) {
	unlock, err := i.locks.lockInteractive(ctx, vault)
	if err != nil {
		i.watches.end(watchKey{vault: vault, path: notePath}, time.Time{})
		return resultcache.Record{}, err
	}
	defer unlock()
	return i.runs.runBegun(ctx, i.newInteractiveJob(vault, notePath))
}

func (i *Interactive) newInteractiveJob(vault domain.VaultID, notePath string) job {
	return job{vaultID: vault, vault: i.open(vault), path: notePath, priority: host.SearchPriorityInteractive, isBackground: false}
}

func (i *Interactive) runIfDue(ctx context.Context, vault domain.VaultID, notePath string) error {
	unlock, err := i.locks.lockInteractive(ctx, vault)
	if err != nil {
		return err
	}
	defer unlock()
	one := i.newInteractiveJob(vault, notePath)
	isWatched := i.watches.isWatched(watchKey{vault: vault, path: notePath})
	check := checkDueSearch(ctx, one.vault, search{path: notePath, name: i.runs.findFileName(ctx, one)}, isWatched, i.getSettings(), getNow(i.clock))
	if !check.isDue {
		return nil
	}
	_, err = i.runs.run(ctx, one)
	return err
}

// StartRunIfDue runs the saved search of the note in the background until ctx ends, as an interactive run
// before the searches of a batch of the vault that wait, when it is due as RunDue reads it with a tab of
// it open; the opening of its tab does so.
func (i *Interactive) StartRunIfDue(ctx context.Context, vault domain.VaultID, notePath string) {
	i.started.Go(func() {
		if err := i.runIfDue(ctx, vault, notePath); err != nil {
			i.log.Debug("saved search: run an opened search", "vault", vault, "path", notePath, "error", err)
		}
	})
}

// StartRunNow runs RunNow in the background until ctx ends, as an edit of the search in the tab does. It
// cancels the check or run of the previous edit of the note, and the next edit of the note or the end of
// its last watch cancels it. The note is running from the call to the end of the run, the wait for the
// runs of the vault on their way included.
func (i *Interactive) StartRunNow(ctx context.Context, vault domain.VaultID, notePath string) {
	key := watchKey{vault: vault, path: notePath}
	ctx, end := i.edits.start(ctx, key, true)
	i.watches.begin(key)
	i.started.Go(func() {
		defer end()
		if _, err := i.runNowBegun(ctx, vault, notePath); err != nil {
			i.log.Debug("saved search: run an edited search", "vault", vault, "path", notePath, "error", err)
		}
	})
}

// CheckQuery runs the query on the core as an interactive search and returns its problems, counted from
// the first line of the query; none when the query is valid and its providers answered.
func (i *Interactive) CheckQuery(ctx context.Context, vault domain.VaultID, query string) ([]resultcache.Problem, error) {
	start := host.SearchStart{Query: query, Priority: host.SearchPriorityInteractive, IsBackground: false}
	result, err := i.runs.runSearch(ctx, i.open(vault).Search, start)
	if err != nil {
		return nil, err
	}
	return convertSearchProblems(result.state.Errors), nil
}

// CheckNoteQuery is CheckQuery for an edit of the note at notePath, and the note is running while it
// checks. It cancels the check or run of the previous edit of the note; the next edit of the note cancels
// it, and it then returns context.Canceled.
func (i *Interactive) CheckNoteQuery(ctx context.Context, vault domain.VaultID, notePath string, query string) ([]resultcache.Problem, error) {
	key := watchKey{vault: vault, path: notePath}
	ctx, end := i.edits.start(ctx, key, false)
	defer end()
	i.watches.begin(key)
	defer i.watches.end(key, time.Time{})
	return i.CheckQuery(ctx, vault, query)
}

// Wait returns when the runs started in the background have ended, those of the batch included.
func (i *Interactive) Wait() {
	i.started.Wait()
}
