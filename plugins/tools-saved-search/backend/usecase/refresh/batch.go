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

const taskTitle = "task.refresh"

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
	lockFeed(ctx context.Context, vault domain.VaultID) (func(), error)
	lockBatch(ctx context.Context, vault domain.VaultID) (func(), error)
	lockBackground(ctx context.Context, vault domain.VaultID) (context.Context, func(), error)
	list() []domain.VaultID
}

// batchWatch shows a note as running while a batch is to run it, and reports whether a tab of a note is
// open.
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

// batchTasks tracks one refresh task for each vault.
type batchTasks interface {
	start(ctx context.Context, vault domain.VaultID, count int) error
	advance(ctx context.Context, vault domain.VaultID)
	report(ctx context.Context, vault domain.VaultID, path string, record resultcache.Record, failure error)
	finish(ctx context.Context, vault domain.VaultID) error
	clearRemovedSearches(ctx context.Context, vault domain.VaultID, searches []search) error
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
	tasks       batchTasks
	log         ports.Log
	getSettings func() Settings
	clock       ports.Clock
	records     *recordLock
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
	b.records.generations[vault]++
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
// of the batch on its way. The note of that search stays running, and the batch runs it again when it is
// still due after the interactive run. Its searches are background searches, for which the core shows no
// task; it reports the runs as one task of the plugin. When a stale search waits, a timer runs RunDue
// again at the end of its wait, for as long as the process lives.
func (b *Batch) RunDue(ctx context.Context, vault domain.VaultID) error {
	unlock, err := b.locks.lockBatch(ctx, vault)
	if err != nil {
		return err
	}
	defer unlock()
	v := b.open(vault)
	due, err := b.listDueSearches(ctx, vault, v)
	// gomutants:disable-next-line EXPRESSION_REMOVE reason="listDueSearches returns no searches on every error"
	if err != nil || len(due) == 0 {
		return err
	}
	return b.runBatch(ctx, vault, v, due)
}

// dueCheck is whether a saved search is due, the time it is due at when it is not, whether it has no good
// run yet and whether a tab of it is open.
type dueCheck struct {
	isDue     bool
	isNew     bool
	isWatched bool
	runAt     time.Time
}

func (b *Batch) listDueSearches(ctx context.Context, vault domain.VaultID, v Vault) ([]search, error) {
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
	if err := b.tasks.clearRemovedSearches(ctx, vault, searches); err != nil {
		return nil, err
	}
	settings, now := b.getSettings(), getNow(b.clock)
	var due, watched []search
	var wakeAt time.Time
	for _, one := range searches {
		key := watchKey{vault: vault, path: one.path}
		check := checkDueSearch(ctx, v, one, b.watches.isWatched(key), settings, now)
		if check.isDue && check.isNew {
			b.watches.queue(key)
		}
		switch {
		case check.isDue && check.isWatched:
			watched = append(watched, one)
		case check.isDue:
			due = append(due, one)
		default:
			wakeAt = getEarlierTime(wakeAt, check.runAt)
		}
	}
	b.schedule(ctx, vault, wakeAt)
	return append(watched, due...), nil
}

func getEarlierTime(first, second time.Time) time.Time {
	if second.IsZero() || (!first.IsZero() && !second.Before(first)) {
		return first
	}
	return second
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
		// gomutants:disable-next-line BRANCH_CASE reason="the missing record has zero computation time and its empty hash differs from the query hash"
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

func (b *Batch) runBatch(ctx context.Context, vault domain.VaultID, v Vault, due []search) (err error) {
	reportErr := b.tasks.start(ctx, vault, len(due))
	defer func() {
		err = errors.Join(err, b.tasks.finish(context.WithoutCancel(ctx), vault))
	}()
	next := 0
	defer func() {
		for _, one := range due[next:] {
			b.watches.dequeue(watchKey{vault: vault, path: one.path})
		}
	}()
	var failures []error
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
			b.log.Warn("saved search: run a due search", "vault", vault, "path", one.path, "error", runErr)
		}
	}
	return errors.Join(errors.Join(failures...), reportErr)
}

func (b *Batch) runQueuedSearch(ctx context.Context, vault domain.VaultID, v Vault, one search) (bool, error) {
	key := watchKey{vault: vault, path: one.path}
	runCtx, unlock, err := b.locks.lockBackground(ctx, vault)
	if err != nil {
		b.watches.dequeue(key)
		return false, err
	}
	defer unlock()
	if !checkDueSearch(runCtx, v, one, b.watches.isWatched(key), b.getSettings(), getNow(b.clock)).isDue {
		b.tasks.advance(ctx, vault)
		b.watches.dequeue(key)
		return false, nil
	}
	b.watches.queue(key)
	batch := job{vaultID: vault, vault: v, path: one.path, priority: host.SearchPriorityBackground, isBackground: true}
	record, err := b.runs.run(runCtx, batch)
	if ctx.Err() == nil && errors.Is(context.Cause(runCtx), errYielded) {
		return true, nil
	}
	b.tasks.report(ctx, vault, one.path, record, err)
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
