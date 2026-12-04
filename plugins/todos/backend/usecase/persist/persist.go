// Package persist keeps a snapshot of the index between runs and brings it up to date from the file
// change feed, so a start reads only the notes that changed while the plugin was not running.
package persist

import (
	"context"
	"crypto/sha256"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/changes"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/todos/backend/domain/index"
	"github.com/jiva-studio/numen/plugins/todos/backend/ports"
)

// SaveDelay is how long the index waits after a change before it writes its snapshot, so a burst of
// changes is one write.
const SaveDelay = 5 * time.Second

const cursorFile = "cursor"

// After runs fn once after the delay and returns what cancels it. The plugin binds it to the timer of
// the SDK clock; a test binds it to a timer it fires by hand.
type After func(delay time.Duration, fn func()) (cancel func())

// CursorStore returns the store the follower keeps its cursor in, over the cursor of the snapshot,
// so the cursor and the notes it stands for are written together.
type CursorStore func(get func() host.FileChangeCursor, set func(host.FileChangeCursor)) changes.Store

// Saver writes the snapshot of the index: SaveDelay after a change, or at once. It keeps the cursor
// of the file change feed that the snapshot reflects. A write that fails after the delay is reported to
// the log.
type Saver struct {
	store     *index.Index
	snapshots ports.Snapshots
	after     After
	log       ports.Log
	mu        sync.Mutex
	cancel    func()
	cursor    host.FileChangeCursor
}

// NewSaver returns a saver with no write pending and no cursor yet.
func NewSaver(store *index.Index, snapshots ports.Snapshots, after After, log ports.Log) *Saver {
	return &Saver{store: store, snapshots: snapshots, after: after, log: log, mu: sync.Mutex{}, cancel: nil, cursor: host.FileChangeCursor{}}
}

// Schedule writes the snapshot SaveDelay from now, unless a write is already waiting.
func (s *Saver) Schedule() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		return
	}
	s.cancel = s.after(SaveDelay, func() {
		s.mu.Lock()
		s.cancel = nil
		s.mu.Unlock()
		s.saveInBackground()
	})
}

// Save writes the snapshot now. The cursor is read before the entries, so the snapshot never stands
// at a cursor past the changes its entries hold.
func (s *Saver) Save() error {
	cursor := s.getCursor()
	entries := s.store.ListEntries()
	notes := make(map[string]ports.SavedNote, len(entries))
	for path, one := range entries {
		notes[path] = ports.SavedNote{Stat: buildSavedStat(one.Stat), Hash: slices.Clone(one.Hash[:]), Tasks: slices.Clone(one.Tasks), Tags: slices.Clone(one.Tags), IsUnreadable: one.IsUnreadable}
	}
	return s.snapshots.Save(ports.Snapshot{Cursor: cursor, Notes: notes})
}

func (s *Saver) saveInBackground() {
	if err := s.Save(); err != nil {
		s.log.Error("save the task snapshot", err)
	}
}

func (s *Saver) restore(ctx context.Context) {
	snapshot, isFound := s.snapshots.Load(ctx)
	if !isFound {
		return
	}
	s.setCursor(snapshot.Cursor)
	entries := make(map[string]index.Entry, len(snapshot.Notes))
	for path, saved := range snapshot.Notes {
		next := index.Entry{Stat: buildFileStat(saved.Stat), IsUnreadable: saved.IsUnreadable, Tasks: saved.Tasks, Tags: saved.Tags, Hash: [sha256.Size]byte{}}
		copy(next.Hash[:], saved.Hash)
		entries[path] = next
	}
	s.store.Restore(entries)
}

func (s *Saver) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
}

func (s *Saver) getCursor() host.FileChangeCursor {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cursor
}

func (s *Saver) setCursor(cursor host.FileChangeCursor) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cursor = cursor
}

// Scanner reads the notes into the index: every note, or the ones a batch of the feed names.
type Scanner interface {
	Scan(ctx context.Context) error
	Apply(ctx context.Context, batch []host.FileChange) error
}

// Feed is the file change feed and the store of the cursor the keeper follows it from.
type Feed struct {
	Changes ports.ChangeFeed
	Cursors CursorStore
}

// Keeper makes the index ready from the snapshot of the last run and writes the snapshot on close.
type Keeper struct {
	saver    *Saver
	revision *index.Revision
	scanner  Scanner
	feed     Feed
}

// NewKeeper returns the keeper of the index the scanner fills; saver writes its snapshot.
func NewKeeper(saver *Saver, revision *index.Revision, scanner Scanner, feed Feed) *Keeper {
	return &Keeper{saver: saver, revision: revision, scanner: scanner, feed: feed}
}

// Start makes the index ready: from the snapshot of the last run and the changes made since, or by
// reading every note when there is no snapshot or the feed cannot continue from it.
func (k *Keeper) Start(ctx context.Context) error {
	k.saver.restore(ctx)
	if err := k.follow(ctx); err != nil {
		return err
	}
	k.revision.MarkReady()
	return nil
}

// Flush brings the index up to the end of the feed and writes its snapshot at once; a failure of the
// feed still writes what the index has, with the cursor it reached. It returns the failures of both.
// An index that is not ready is not written.
func (k *Keeper) Flush(ctx context.Context) error {
	k.saver.stop()
	if !k.revision.GetState().IsReady {
		return nil
	}
	return errors.Join(k.follow(ctx), k.saver.Save())
}

func (k *Keeper) follow(ctx context.Context) error {
	from := changes.Source{Feed: k.feed.Changes, Store: k.feed.Cursors(k.saver.getCursor, k.saver.setCursor), CursorFile: cursorFile}
	events := []string{host.EventFileAdded, host.EventFileChanged, host.EventFileMoved, host.EventFileRemoved, host.EventNoteFrontmatterChanged}
	return changes.Follow(ctx, from, events, k.scanner.Apply, k.scanner.Scan)
}

func buildSavedStat(stat domain.FileStat) ports.SavedStat {
	return ports.SavedStat{
		Path: stat.Path, Kind: string(stat.Kind), Size: stat.Size, ModTime: stat.ModTime,
		FileID: uint64(stat.FileID), Hash: stat.Hash, Version: stat.Version,
	}
}

func buildFileStat(stat ports.SavedStat) domain.FileStat {
	return domain.FileStat{
		Path: stat.Path, Kind: domain.SourceKind(stat.Kind), Size: stat.Size, ModTime: stat.ModTime,
		FileID: domain.FileID(stat.FileID), Hash: stat.Hash, Version: stat.Version,
	}
}
