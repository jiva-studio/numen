// Package feed starts the recognition of the scans of a vault that the file change feed names as
// added or changed. It keeps the scans it started in the plugin's folder of the vault's store, by the
// number the index keeps each file under, until their recognitions end, so a recognition the plugin
// stopped in starts again when the plugin runs next.
package feed

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/changes"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/progress"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/scan"
)

// CursorFile is the file of the plugin's store folder the cursor of the feed of a vault is kept in.
const CursorFile = "feed.cursor.json"

// PendingFile is the file of the plugin's store folder the scans whose recognition has not ended are
// kept in.
const PendingFile = "feed.pending.json"

// State is what a start did for a file.
type State int

const (
	// StateStarted is a recognition the start began.
	StateStarted State = iota + 1
	// StateRunning is a recognition that was running already.
	StateRunning
	// StateDone is a file whose recognition is the live text version for its bytes now.
	StateDone
)

// Runs starts and stops the recognitions of the files of a vault.
type Runs interface {
	// Start starts the recognition of the file unless one runs or its text is made.
	Start(ctx context.Context, vault domain.VaultID, path string) (State, error)
	IsRunning(ctx context.Context, vault domain.VaultID, path string) (bool, error)
	// Cancel stops the recognition of the file if one runs.
	Cancel(vault domain.VaultID, path string)
}

// PendingFormat is the content of PendingFile.
type PendingFormat interface {
	// ParseFiles returns the files the content keeps, and false for content that is not of the version read.
	ParseFiles(content []byte) (files map[int64]string, isRead bool)
	EncodeFiles(files map[int64]string) ([]byte, error)
}

// Files is the file change feed and file lookup of one vault.
type Files interface {
	host.FileChangeLister
	StatFile(ctx context.Context, path string) (domain.FileStat, error)
}

// Store is the plugin's folder of the store of one vault.
type Store interface {
	changes.Store
	List(ctx context.Context) ([]host.StoreFile, error)
	Delete(ctx context.Context, name string) error
}

// RecordFormat parses a progress record kept in the plugin's folder.
type RecordFormat interface {
	ParseRecord(raw []byte) (*progress.Record, error)
}

// Vault is the feed of one vault, the plugin's folder of its store, the format of the pending file in it,
// and the format of its progress records.
type Vault struct {
	Feed    Files
	Store   Store
	Pending PendingFormat
	Records RecordFormat
}

func getEvents() []string {
	return []string{host.EventFileAdded, host.EventFileChanged, host.EventFileMoved, host.EventFileRemoved}
}

// Follower brings the recognitions of each vault up to date with its file change feed.
type Follower struct {
	open   func(id domain.VaultID) Vault
	runs   Runs
	report func(what string, err error)
	mu     sync.Mutex
	vaults map[domain.VaultID]*vaultScans
}

// vaultScans is what the follower knows of one vault. pending is the scans whose recognition has not
// ended, by the number the index keeps each under; started is the paths this process started. isLoaded
// is false until PendingFile was read, and again after an update failed. isSwept is true once orphaned progress records have been swept for this vault.
type vaultScans struct {
	mu       sync.Mutex
	isLoaded bool
	isSwept  bool
	pending  map[int64]string
	started  map[string]bool
}

// New returns the follower of the vaults open opens, starting the recognitions through runs. report
// receives the failure of a start, which is tried again on the next update.
func New(open func(id domain.VaultID) Vault, runs Runs, report func(what string, err error)) *Follower {
	return &Follower{open: open, runs: runs, report: report, mu: sync.Mutex{}, vaults: map[domain.VaultID]*vaultScans{}}
}

func (f *Follower) getVault(id domain.VaultID) *vaultScans {
	f.mu.Lock()
	defer f.mu.Unlock()
	one, ok := f.vaults[id]
	if !ok {
		one = &vaultScans{mu: sync.Mutex{}, isLoaded: false, isSwept: false, pending: map[int64]string{}, started: map[string]bool{}}
		f.vaults[id] = one
	}
	return one
}

// Execute reads the feed of the vault from the cursor, keeps the scans added or changed since, drops the
// progress records of scans that left the vault, and starts the recognition of each kept scan that has none
// running and no text for its bytes now. The first run and a reset of the feed sweep orphaned progress records.
func (f *Follower) Execute(ctx context.Context, id domain.VaultID) error {
	one := f.getVault(id)
	one.mu.Lock()
	defer one.mu.Unlock()
	u := update{runs: f.runs, report: f.report, id: id, vault: f.open(id), scans: one}
	from := changes.Source{Feed: u.vault.Feed, Store: u.vault.Store, CursorFile: CursorFile}
	if err := one.load(ctx, u.vault, from); err != nil {
		return err
	}
	if err := changes.Follow(ctx, from, getEvents(), u.apply, u.review); err != nil {
		one.isLoaded = false
		one.isSwept = false
		return fmt.Errorf("follow the file changes: %w", err)
	}
	if !one.isSwept {
		if err := u.sweepProgressRecords(ctx); err != nil {
			return err
		}
		one.isSwept = true
	}
	return u.startPendingRuns(ctx)
}

// ExecuteAfterRun executes when the scan at the path still waits for a recognition of its own after a run of it
// ended: the scan changed during that run.
func (f *Follower) ExecuteAfterRun(ctx context.Context, id domain.VaultID, path string) error {
	if !f.getVault(id).isWaiting(path) {
		return nil
	}
	return f.Execute(ctx, id)
}

func (v *vaultScans) isWaiting(path string) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return !v.started[path] && slices.Contains(slices.Collect(maps.Values(v.pending)), path)
}

func (v *vaultScans) load(ctx context.Context, vault Vault, from changes.Source) error {
	if v.isLoaded {
		return nil
	}
	files, ok, err := readPendingFiles(ctx, vault)
	if err != nil {
		return err
	}
	if !ok {
		if err := changes.Forget(ctx, from); err != nil {
			return err
		}
		files = map[int64]string{}
	}
	v.pending, v.isLoaded = files, true
	return nil
}

// update is one Execute over one vault.
type update struct {
	runs   Runs
	report func(what string, err error)
	id     domain.VaultID
	vault  Vault
	scans  *vaultScans
}

func (u update) apply(ctx context.Context, batch []host.FileChange) error {
	removed := u.keep(batch)
	if err := writePendingFiles(ctx, u.vault, u.scans.pending); err != nil {
		return err
	}
	return u.dropProgressRecords(ctx, removed)
}

func (u update) keep(batch []host.FileChange) []string {
	removed := map[string]bool{}
	for _, change := range batch {
		u.applyChange(change, removed)
	}
	return slices.Sorted(maps.Keys(removed))
}

func (u update) applyChange(change host.FileChange, removed map[string]bool) {
	switch change.Event {
	case host.EventFileAdded, host.EventFileChanged:
		delete(u.scans.started, change.Path)
		delete(removed, change.Path)
		u.keepScan(change)
	case host.EventFileMoved:
		u.markMovedOldPath(change, removed)
		delete(removed, change.Path)
		u.keepScan(change)
	case host.EventFileRemoved:
		delete(u.scans.pending, change.SourceID)
		delete(u.scans.started, change.Path)
		if scan.IsScan(change.Path) {
			removed[change.Path] = true
		}
	}
}

func (u update) markMovedOldPath(change host.FileChange, removed map[string]bool) {
	prev, ok := u.scans.pending[change.SourceID]
	if !ok || prev == change.Path || !scan.IsScan(prev) {
		return
	}
	delete(u.scans.started, prev)
	removed[prev] = true
}

func (u update) dropProgressRecords(ctx context.Context, paths []string) error {
	for _, path := range paths {
		u.runs.Cancel(u.id, path)
		if err := u.vault.Store.Delete(ctx, progress.GetRecordName(path)); err != nil {
			return fmt.Errorf("delete the progress of %s: %w", path, err)
		}
	}
	return nil
}

func (u update) keepScan(change host.FileChange) {
	if scan.IsScan(change.Path) {
		u.scans.pending[change.SourceID] = change.Path
		return
	}
	delete(u.scans.pending, change.SourceID)
}

func (u update) review(ctx context.Context) error {
	head, err := u.vault.Feed.ListFileChanges(ctx, host.FileChangeQuery{Since: host.FileChangeCursor{}, Events: getEvents()})
	if err != nil {
		return fmt.Errorf("read the file changes: %w", err)
	}
	clear(u.scans.pending)
	since := host.FileChangeCursor{FeedID: head.Next.FeedID, Seq: 0}
	for {
		page, err := u.vault.Feed.ListFileChanges(ctx, host.FileChangeQuery{
			Since: since, Events: []string{host.EventFileAdded, host.EventFileChanged},
		})
		if err != nil {
			return fmt.Errorf("read the files: %w", err)
		}
		if page.IsReset {
			u.report("walk the scans", errors.New("the file change feed no longer holds every file"))
			break
		}
		u.keep(page.Changes)
		since = page.Next
		if !page.HasMore {
			break
		}
	}
	if err := writePendingFiles(ctx, u.vault, u.scans.pending); err != nil {
		return err
	}
	if err := u.sweepProgressRecords(ctx); err != nil {
		return err
	}
	u.scans.isSwept = true
	return nil
}

func (u update) sweepProgressRecords(ctx context.Context) error {
	if u.vault.Records == nil {
		return nil
	}
	files, err := u.vault.Store.List(ctx)
	if err != nil {
		return fmt.Errorf("list the progress records: %w", err)
	}
	var failed []error
	for _, file := range files {
		if !progress.IsRecordName(file.Name) {
			continue
		}
		if err := u.sweepRecord(ctx, file.Name); err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

func (u update) sweepRecord(ctx context.Context, name string) error {
	raw, err := u.vault.Store.Read(ctx, name)
	if errors.Is(err, host.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", name, err)
	}
	path, ok := readRecordPath(u.vault.Records, name, raw)
	if !ok || !isMissing(ctx, u.vault.Feed, path) {
		return nil
	}
	u.runs.Cancel(u.id, path)
	if err := u.vault.Store.Delete(ctx, name); err != nil {
		return fmt.Errorf("delete %s: %w", name, err)
	}
	return nil
}

func readRecordPath(format RecordFormat, name string, raw []byte) (string, bool) {
	rec, err := format.ParseRecord(raw)
	if err != nil || rec.Path == "" || progress.GetRecordName(rec.Path) != name {
		return "", false
	}
	return rec.Path, true
}

func isMissing(ctx context.Context, files Files, path string) bool {
	_, err := files.StatFile(ctx, path)
	return errors.Is(err, host.ErrNotExist)
}

func (u update) startPendingRuns(ctx context.Context) error {
	ids := slices.SortedFunc(maps.Keys(u.scans.pending), cmp.Compare[int64])
	isChanged := false
	for _, id := range ids {
		isEnded, err := u.startScan(ctx, u.scans.pending[id])
		if err != nil {
			return err
		}
		if isEnded {
			delete(u.scans.pending, id)
			isChanged = true
		}
	}
	if !isChanged {
		return nil
	}
	return writePendingFiles(ctx, u.vault, u.scans.pending)
}

func (u update) startScan(ctx context.Context, path string) (bool, error) {
	if u.scans.started[path] {
		isRunning, err := u.runs.IsRunning(ctx, u.id, path)
		if err != nil {
			return false, err
		}
		if !isRunning {
			delete(u.scans.started, path)
		}
		return !isRunning, nil
	}
	state, err := u.runs.Start(ctx, u.id, path)
	if err != nil {
		u.report("recognize "+path, err)
		return false, nil
	}
	switch state {
	case StateDone:
		return true, nil
	case StateRunning:
		// The run may read the bytes from before the change.
		return false, nil
	case StateStarted:
	}
	u.scans.started[path] = true
	return false, nil
}

func readPendingFiles(ctx context.Context, vault Vault) (map[int64]string, bool, error) {
	content, err := vault.Store.Read(ctx, PendingFile)
	if errors.Is(err, host.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read %s: %w", PendingFile, err)
	}
	files, ok := vault.Pending.ParseFiles(content)
	return files, ok, nil
}

func writePendingFiles(ctx context.Context, vault Vault, files map[int64]string) error {
	content, err := vault.Pending.EncodeFiles(files)
	if err != nil {
		return err
	}
	if err := vault.Store.Write(ctx, PendingFile, content); err != nil {
		return fmt.Errorf("write %s: %w", PendingFile, err)
	}
	return nil
}
