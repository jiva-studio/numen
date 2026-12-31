// Package feed starts the transcription of the recordings of a vault that the file change feed
// names as added or changed. It keeps the recordings it started in the plugin's folder of the
// vault's store, by the number the index keeps each file under, until their transcriptions end, so
// a transcription the plugin stopped in starts again when the plugin runs next.
package feed

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/changes"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/recording"
)

// CursorFile is the file of the plugin's store folder the cursor of the feed of a vault is kept in.
const CursorFile = "feed.cursor.json"

// PendingFile is the file of the plugin's store folder the recordings whose transcription has not
// ended are kept in.
const PendingFile = "feed.pending.json"

// State is what a start did for a file.
type State int

const (
	// StateStarted is a transcription the start began.
	// gomutants:disable-next-line ARITHMETIC_BASE,INTEGER_DECREMENT,INTEGER_INCREMENT reason="the states are compared only with each other by name; the zero state comes only with an error, which is read first"
	StateStarted State = iota + 1
	// StateRunning is a transcription that was running already.
	StateRunning
	// StateDone is a file whose transcription is the live text version for its bytes now.
	StateDone
)

// Runs starts the transcriptions of the files of a vault.
type Runs interface {
	// Start starts the transcription of the file unless one runs or its text is made.
	// retry marks a deferred start failure or a shutdown cancellation before the run ends.
	Start(ctx context.Context, vault domain.VaultID, path string, retry func()) (State, error)
	IsRunning(ctx context.Context, vault domain.VaultID, path string) (bool, error)
}

// PendingFormat is the content of PendingFile.
type PendingFormat interface {
	// ParseFiles returns the files the content keeps, and false for content that is not of the version read.
	ParseFiles(content []byte) (files map[int64]string, isRead bool)
	EncodeFiles(files map[int64]string) ([]byte, error)
}

// Vault is the feed of one vault, the plugin's folder of its store and the format of the pending file in it.
type Vault struct {
	Feed    host.FileChangeLister
	Store   changes.Store
	Pending PendingFormat
}

func getEvents() []string {
	return []string{host.EventFileAdded, host.EventFileChanged, host.EventFileMoved, host.EventFileRemoved}
}

// Follower brings the transcriptions of each vault up to date with its file change feed.
type Follower struct {
	open    func(id domain.VaultID) Vault
	getRuns func(ctx context.Context, id domain.VaultID) Runs
	report  func(what string, err error)
	mu      sync.Mutex
	vaults  map[domain.VaultID]*vaultRecordings
}

// vaultRecordings is what the follower knows of one vault. pending is the recordings whose
// transcription has not ended, by the number the index keeps each under; started tracks whether
// each start needs a retry. isLoaded is false until PendingFile was read, and again after an
// update failed.
type vaultRecordings struct {
	mu       sync.Mutex
	isLoaded bool
	pending  map[int64]string
	started  map[string]*atomic.Bool
}

// New returns the follower of the vaults open opens. getRuns prepares a batch, returning nil while it must wait.
func New(open func(id domain.VaultID) Vault, getRuns func(context.Context, domain.VaultID) Runs, report func(what string, err error)) *Follower {
	return &Follower{open: open, getRuns: getRuns, report: report, mu: sync.Mutex{}, vaults: map[domain.VaultID]*vaultRecordings{}}
}

func (f *Follower) getVault(id domain.VaultID) *vaultRecordings {
	f.mu.Lock()
	defer f.mu.Unlock()
	one, ok := f.vaults[id]
	if !ok {
		one = &vaultRecordings{mu: sync.Mutex{}, isLoaded: false, pending: map[int64]string{}, started: map[string]*atomic.Bool{}}
		f.vaults[id] = one
	}
	return one
}

// Execute reads the feed of the vault from the cursor, keeps the recordings added or changed since,
// and starts the transcription of each kept recording that has none running and no text for its
// bytes now. A reset of the feed walks every recording of the vault.
func (f *Follower) Execute(ctx context.Context, id domain.VaultID) error {
	one := f.getVault(id)
	one.mu.Lock()
	defer one.mu.Unlock()
	u := update{runs: nil, report: f.report, id: id, vault: f.open(id), recordings: one}
	from := changes.Source{Feed: u.vault.Feed, Store: u.vault.Store, CursorFile: CursorFile}
	if err := one.load(ctx, u.vault, from); err != nil {
		return err
	}
	if err := changes.Follow(ctx, from, getEvents(), u.apply, u.review); err != nil {
		// gomutants:disable-next-line STATEMENT_REMOVE reason="a failed follow keeps its cursor, so the next update replays the same batches, which set and delete by number alone, or the same review, which clears the set first"
		one.isLoaded = false
		return fmt.Errorf("follow the file changes: %w", err)
	}
	if len(one.pending) == 0 {
		return nil
	}
	u.runs = f.getRuns(ctx, id)
	if u.runs == nil {
		return ctx.Err()
	}
	return u.startPendingRuns(ctx)
}

// ExecuteAfterRun executes when the recording at the path still waits for a transcription of its own after a run of it
// ended: the recording changed during that run.
func (f *Follower) ExecuteAfterRun(ctx context.Context, id domain.VaultID, path string) error {
	if !f.getVault(id).isWaiting(path) {
		return nil
	}
	return f.Execute(ctx, id)
}

func (v *vaultRecordings) isWaiting(path string) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	_, isStarted := v.started[path]
	return !isStarted && slices.Contains(slices.Collect(maps.Values(v.pending)), path)
}

func (v *vaultRecordings) load(ctx context.Context, vault Vault, from changes.Source) error {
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
	runs       Runs
	report     func(what string, err error)
	id         domain.VaultID
	vault      Vault
	recordings *vaultRecordings
}

func (u update) apply(ctx context.Context, batch []host.FileChange) error {
	u.keep(batch)
	return writePendingFiles(ctx, u.vault, u.recordings.pending)
}

func (u update) keep(batch []host.FileChange) {
	for _, change := range batch {
		switch change.Event {
		case host.EventFileAdded, host.EventFileChanged:
			delete(u.recordings.started, change.Path)
			u.keepRecording(change)
		case host.EventFileMoved:
			u.keepRecording(change)
		case host.EventFileRemoved:
			delete(u.recordings.pending, change.SourceID)
		}
	}
}

func (u update) keepRecording(change host.FileChange) {
	if recording.IsRecording(change.Path) {
		u.recordings.pending[change.SourceID] = change.Path
		return
	}
	delete(u.recordings.pending, change.SourceID)
}

func (u update) review(ctx context.Context) error {
	clear(u.recordings.pending)
	keep := func(_ context.Context, batch []host.FileChange) error {
		u.keep(batch)
		return nil
	}
	if _, err := changes.ReadAll(ctx, u.vault.Feed, keep); err != nil {
		return err
	}
	return writePendingFiles(ctx, u.vault, u.recordings.pending)
}

func (u update) startPendingRuns(ctx context.Context) error {
	ids := slices.SortedFunc(maps.Keys(u.recordings.pending), cmp.Compare[int64])
	isChanged := false
	for _, id := range ids {
		isEnded, err := u.startRecording(ctx, u.recordings.pending[id])
		if err != nil {
			return err
		}
		if isEnded {
			delete(u.recordings.pending, id)
			isChanged = true
		}
	}
	if !isChanged {
		return nil
	}
	return writePendingFiles(ctx, u.vault, u.recordings.pending)
}

func (u update) checkStart(ctx context.Context, path string) (needsStart, isEnded bool, err error) {
	retry, ok := u.recordings.started[path]
	if !ok {
		return true, false, nil
	}
	isRunning, err := u.runs.IsRunning(ctx, u.id, path)
	if err != nil || isRunning {
		return false, false, err
	}
	delete(u.recordings.started, path)
	needsStart = retry.Load()
	return needsStart, !needsStart, nil
}

func (u update) startRecording(ctx context.Context, path string) (bool, error) {
	needsStart, isEnded, err := u.checkStart(ctx, path)
	if err != nil || !needsStart {
		return isEnded, err
	}
	retry := &atomic.Bool{}
	state, err := u.runs.Start(ctx, u.id, path, func() { retry.Store(true) })
	if err != nil {
		u.report("transcribe "+path, err)
		return false, nil
	}
	switch state {
	case StateDone:
		return true, nil
	case StateRunning:
		// a run of bytes from before the change; the recording stays pending and is started again after it
		return false, nil
	case StateStarted:
	}
	u.recordings.started[path] = retry
	return false, nil
}

func readPendingFiles(ctx context.Context, vault Vault) (map[int64]string, bool, error) {
	content, err := vault.Store.Read(ctx, PendingFile)
	if errors.Is(err, host.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		// gomutants:disable-next-line RETURN_TRUE reason="the one caller returns the error before it reads whether the file was read"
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
