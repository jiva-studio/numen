package refresh

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/domain/resultcache"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/searchnote"
)

const (
	taskID    = "saved-search-refresh"
	taskTitle = "Refreshing saved searches"
)

// ErrNotASearch is what a note gets that is not of type search.
var ErrNotASearch = searchnote.ErrNotASearch

// search is a saved search note of a vault and the name of its cache file.
type search struct {
	path string
	name string
}

// batchLock holds a vault for one batch, and for one search of a batch after the interactive runs of the
// vault that wait; it lists the vaults it has held.
type batchLock interface {
	lockBatch(ctx context.Context, vault domain.VaultID) (func(), error)
	lockBackground(ctx context.Context, vault domain.VaultID) (context.Context, func(), error)
	list() []domain.VaultID
}

// batchWatch shows the notes without a good run as running while a batch is to run them, and reports
// whether a tab of a note is open.
type batchWatch interface {
	queue(key watchKey)
	dequeue(key watchKey)
	isWatched(key watchKey) bool
}

// wakeTimer runs a function when the earliest wait of a stale search of a vault ends.
type wakeTimer interface {
	set(vault domain.VaultID, delay time.Duration, run func())
}

// batchRun runs one saved search.
type batchRun interface {
	run(ctx context.Context, one job) (resultcache.Record, error)
}

// batchStop cancels every background run of the batch when closed.
type batchStop interface {
	cancel()
	done() <-chan struct{}
}

type stopSignal struct {
	ch   chan struct{}
	once sync.Once
}

func (s *stopSignal) cancel() {
	s.once.Do(func() { close(s.ch) })
}

func (s *stopSignal) done() <-chan struct{} {
	return s.ch
}

// Batch marks the saved searches of a vault stale and runs the ones that are due one after another, in
// the background and as one task of the plugin.
type Batch struct {
	open        func(id domain.VaultID) Vault
	tasks       ports.Tasks
	log         ports.Log
	getSettings func() Settings
	clock       ports.Clock
	records     *sync.Mutex
	started     *sync.WaitGroup
	locks       batchLock
	watches     batchWatch
	timers      wakeTimer
	runs        batchRun
	stop        batchStop
}

// MarkStale marks every saved search of the vault stale from now, where it is not stale already. A search
// without a cache gets none: it is due anyway. It does not wait for a run of the vault.
func (b *Batch) MarkStale(ctx context.Context, vault domain.VaultID) error {
	v := b.open(vault)
	searches, err := listSearches(ctx, v)
	if err != nil {
		return err
	}
	now := getNow(b.clock)
	b.records.Lock()
	defer b.records.Unlock()
	for _, one := range searches {
		record, hasRecord, err := readRecord(ctx, v, one.name)
		if err != nil {
			return err
		}
		if !hasRecord || record.StaleSince != nil {
			continue
		}
		record.StaleSince = &now
		if err := writeRecord(ctx, v, one.name, record); err != nil {
			return err
		}
	}
	return nil
}

// RunDue deletes the caches of notes that are no longer saved searches of the vault and runs, one after
// another, every saved search that is due: one without a cache, one whose query changed since its run,
// and one marked stale whose cooldown since its last run ended or, while a tab of it is open, whose short
// debounce since it went stale ended. The searches open in a tab go first, the others in path order. A
// search without a good run is running from the start of the batch. Before each search the batch lets the
// interactive runs of the vault that wait go first, and an interactive run that comes cancels the search
// of the batch on its way, which the batch runs again after it. Its searches are background searches, for
// which the core shows no task; it reports the runs as one task of the plugin. When a stale search waits,
// a timer runs RunDue again at the end of its wait, for as long as the process lives.
func (b *Batch) RunDue(ctx context.Context, vault domain.VaultID) error {
	unlock, err := b.locks.lockBatch(ctx, vault)
	if err != nil {
		return err
	}
	defer unlock()
	v := b.open(vault)
	due, err := b.listDueSearches(ctx, vault, v)
	if err != nil || len(due) == 0 {
		return err
	}
	return b.runBatch(ctx, vault, v, due)
}

// dueSearch is a saved search a batch runs, and whether it has no good run yet.
type dueSearch struct {
	search
	isNew bool
}

// dueCheck is whether a saved search is due, the time it is due at when it is not, whether it has no good
// run yet and whether a tab of it is open.
type dueCheck struct {
	isDue     bool
	isNew     bool
	isWatched bool
	runAt     time.Time
}

func (b *Batch) listDueSearches(ctx context.Context, vault domain.VaultID, v Vault) ([]dueSearch, error) {
	_, unlock, err := b.locks.lockBackground(ctx, vault)
	if err != nil {
		return nil, err
	}
	defer unlock()
	searches, err := listSearches(ctx, v)
	if err != nil {
		return nil, err
	}
	if err := deleteOtherFiles(ctx, v, searches); err != nil {
		return nil, err
	}
	settings, now := b.getSettings(), getNow(b.clock)
	var due, watched []dueSearch
	var wakeAt time.Time
	for _, one := range searches {
		isWatched := b.watches.isWatched(watchKey{vault: vault, path: one.path})
		check := checkDueSearch(ctx, v, one, isWatched, settings, now)
		switch {
		case check.isDue && check.isWatched:
			watched = append(watched, dueSearch{search: one, isNew: check.isNew})
		case check.isDue:
			due = append(due, dueSearch{search: one, isNew: check.isNew})
		case !check.runAt.IsZero() && (wakeAt.IsZero() || check.runAt.Before(wakeAt)):
			wakeAt = check.runAt
		}
	}
	b.schedule(ctx, vault, wakeAt)
	return append(watched, due...), nil
}

func checkDueSearch(ctx context.Context, v Vault, one search, isWatched bool, settings Settings, now time.Time) dueCheck {
	check := dueCheck{isDue: true, isNew: false, isWatched: isWatched, runAt: time.Time{}}
	raw, stat, err := v.Notes.Read(ctx, one.path)
	if err != nil {
		return check
	}
	record, hasRecord, err := readRecord(ctx, v, one.name)
	switch {
	case err != nil:
		return check
	case !hasRecord:
		check.isNew = true
		return check
	}
	check.isNew = record.ComputedAt.IsZero()
	switch {
	case isChanged(readTarget(stat, raw), record):
		return check
	case record.StaleSince == nil:
		check.isDue = false
		return check
	}
	runAt := getRunTime(record, settings, isWatched)
	if now.Before(runAt) {
		check.isDue, check.runAt = false, runAt
	}
	return check
}

func (b *Batch) schedule(ctx context.Context, vault domain.VaultID, wakeAt time.Time) {
	var delay time.Duration
	if !wakeAt.IsZero() {
		delay = max(wakeAt.Sub(b.clock.Now()), time.Second)
	}
	detached := context.WithoutCancel(ctx)
	b.timers.set(vault, delay, func() {
		if err := b.RunDue(detached, vault); err != nil {
			b.log.Debug("saved search: run the due searches at the end of the cooldown", "vault", vault, "error", err)
		}
	})
}

func (b *Batch) runBatch(ctx context.Context, vault domain.VaultID, v Vault, due []dueSearch) (err error) {
	task := host.Task{
		ID: taskID, Title: taskTitle, Detail: "", CompletedCount: 0, TotalCount: int64(len(due)), Unit: host.UnitThings,
		FailureReason: "", IsUserStarted: false,
	}
	reportErr := b.tasks.ReportTask(ctx, task)
	defer func() {
		err = errors.Join(err, b.tasks.FinishTask(context.WithoutCancel(ctx), taskID))
	}()
	for _, one := range due {
		if one.isNew {
			b.watches.queue(watchKey{vault: vault, path: one.path})
		}
	}
	next := 0
	defer func() {
		for _, one := range due[next:] {
			if one.isNew {
				b.watches.dequeue(watchKey{vault: vault, path: one.path})
			}
		}
	}()
	var failures []error
	var reasons []string
	for next < len(due) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		one := due[next]
		isYielded, runErr := b.runQueuedSearch(ctx, vault, v, one)
		if isYielded {
			continue
		}
		next++
		if runErr != nil {
			failures = append(failures, fmt.Errorf("%s: %w", one.path, runErr))
			reasons = append(reasons, fmt.Sprintf("%s: %v", one.path, runErr))
		}
		task.CompletedCount, task.FailureReason = int64(next), strings.Join(reasons, "; ")
		reportErr = errors.Join(reportErr, b.tasks.ReportTask(ctx, task))
	}
	return errors.Join(errors.Join(failures...), reportErr)
}

func (b *Batch) runQueuedSearch(ctx context.Context, vault domain.VaultID, v Vault, one dueSearch) (bool, error) {
	key := watchKey{vault: vault, path: one.path}
	runCtx, unlock, err := b.locks.lockBackground(ctx, vault)
	if err != nil {
		b.watches.dequeue(key)
		return false, err
	}
	defer unlock()
	if !checkDueSearch(runCtx, v, one.search, b.watches.isWatched(key), b.getSettings(), getNow(b.clock)).isDue {
		b.watches.dequeue(key)
		return false, nil
	}
	batch := job{vaultID: vault, vault: v, path: one.path, priority: host.SearchPriorityBackground, isBackground: true}
	_, err = b.runs.run(runCtx, batch)
	if ctx.Err() == nil && errors.Is(context.Cause(runCtx), errYielded) {
		return true, nil
	}
	b.watches.dequeue(key)
	return false, err
}

func listSearches(ctx context.Context, v Vault) ([]search, error) {
	paths, err := v.Notes.ListPathsOfType(ctx, searchnote.NoteType)
	if err != nil {
		return nil, err
	}
	slices.Sort(paths)
	refs, err := v.Lookup.GetNotes(ctx, paths)
	if err != nil {
		return nil, err
	}
	searches := make([]search, len(paths))
	for i, notePath := range paths {
		searches[i] = search{path: notePath, name: resultcache.GetFileName(refs[notePath].ID, notePath)}
	}
	return searches, nil
}

func deleteOtherFiles(ctx context.Context, v Vault, searches []search) error {
	files, err := v.Store.List(ctx)
	if err != nil {
		return err
	}
	names := make(map[string]bool, len(searches))
	for _, one := range searches {
		names[one.name] = true
	}
	for _, file := range files {
		if !strings.HasSuffix(file.Name, ".json") || names[file.Name] {
			continue
		}
		if err := v.Store.Delete(ctx, file.Name); err != nil {
			return err
		}
	}
	return nil
}

// Cancel stops every background run started by StartRunDue.
func (b *Batch) Cancel() {
	b.stop.cancel()
}

// StartRunDue runs RunDue in the background until ctx ends or Cancel is called, as an index change, the
// opening of a tab and a change of the settings do.
func (b *Batch) StartRunDue(ctx context.Context, vault domain.VaultID) {
	b.started.Go(func() {
		runCtx, cancel := context.WithCancel(ctx)
		watcherExited := make(chan struct{})
		go func() {
			defer close(watcherExited)
			select {
			case <-b.stop.done():
				cancel()
			case <-runCtx.Done():
			}
		}()
		defer func() {
			cancel()
			<-watcherExited
		}()
		if err := b.RunDue(runCtx, vault); err != nil {
			b.log.Debug("saved search: run the due searches", "vault", vault, "error", err)
		}
	})
}

// ListVaults returns, in order, the vaults whose searches the runs have run.
func (b *Batch) ListVaults() []domain.VaultID {
	return b.locks.list()
}
