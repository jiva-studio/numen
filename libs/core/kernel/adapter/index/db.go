// Package index is the cache the notes are queried from. The vaults on disk are
// what is true; this is what makes them fast to ask questions of.
//
// It owns the connection and the schema, and hands out the repositories that
// use them. Each aggregate lives in its own package beside its own SQL, so
// adding one is a new folder.
package index

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"runtime"
	"slices"
	"strings"

	// The driver and the vector extension register themselves under the names
	// a DSN opens them by, and nothing here names either package.
	_ "modernc.org/sqlite"
	_ "modernc.org/sqlite/vec"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/changefeed"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/note"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/revisions"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// DB owns the connections.
// There are two pools, because SQLite has one writer and any number of readers.
// The write pool is one connection, so writers queue in Go. The read pool is
// sized to the cores: in WAL mode a reader never waits for the writer.
// Several processes may open the one file; see sqlwrite for the retry.
type DB struct {
	write          *sql.DB
	read           *sql.DB
	version        *sql.DB
	minimum        chunk.Minimum
	applied        appliedMinimum
	frontmatter    *note.FrontmatterChanges
	feed           *changefeed.Changes
	noteCache      *note.Cache
	historyChanges *revisions.Counter[domain.VaultID]
}

// busyTimeout waits for a writer, up to five seconds, before SQLITE_BUSY. The check of the file before the pool
// opens waits as well: the last connection of this process to close checkpoints the WAL under an exclusive lock.
const busyTimeout = "busy_timeout(5000)"

func getPragmas() []string {
	return []string{
		// WAL so a long scan does not block readers. This one is persisted in the
		// database header, and belongs with the rest all the same.
		"journal_mode(WAL)",
		// Foreign keys so removing a vault cannot leave rows pointing at nothing.
		"foreign_keys(1)",
		// Wait for a writer, up to five seconds, before SQLITE_BUSY. The writer being
		// waited for may be in another process, and a write that exhausted the wait
		// retries.
		busyTimeout,
		// Pages are read from the mapped file, shared by every connection, up to
		// 256 MiB of it.
		"mmap_size(268435456)",
		// Intermediate sort B-trees and temporary tables stay in memory.
		"temp_store(MEMORY)",
		"cache_size(-65536)",
	}
}

const (
	shipped        = "synchronous(NORMAL)"
	unsynchronized = "synchronous(OFF)"
)

// Option is what an index is opened with.
type Option func(*settings)

// settings are what one index is opened with, and nothing outside this call
// reads them.
type settings struct {
	synchronous string
	clock       QueryClock
	handleQuery func(logs.Entry)
}

// DisableSync opens an index that does not wait for the disk on a commit. WAL, the single
// writer and the busy timeout stay as they are; only the moment of the flush moves.
func DisableSync() Option {
	return func(s *settings) { s.synchronous = unsynchronized }
}

func Open(ctx context.Context, path string, opts ...Option) (*DB, error) {
	// A commit waits for the disk. The index is a cache: a crash costs a
	// rescan, never data, and NORMAL under WAL is what that is worth.
	pos := settings{synchronous: shipped}
	for _, one := range opts {
		one(&pos)
	}

	// A file this build cannot use is read before the pool below sets WAL on it.
	if err := checkFile(ctx, path); errors.Is(err, errUnknownVersion) {
		if err := removeIndexFiles(path); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}

	// The first connection reports an unusable path.
	write, err := openSQLitePool(writeDSN(path, pos), "write", pos)
	if err != nil {
		return nil, fmt.Errorf("open the index at %s: %w", path, err)
	}
	// One writer. More connections would only mean more of them failing on a
	// busy lock.
	write.SetMaxOpenConns(1)

	if err := migrate(ctx, write, path); err != nil {
		return nil, errors.Join(err, write.Close())
	}

	read, err := openSQLitePool(buildDSN(path, pos), "read", pos)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("open the index at %s: %w", path, err), write.Close())
	}
	read.SetMaxOpenConns(max(4, runtime.NumCPU()))
	read.SetMaxIdleConns(max(2, runtime.NumCPU()/2))
	version, err := openSQLitePool(buildDSN(path, pos), "version", pos)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("open the index at %s: %w", path, err), read.Close(), write.Close())
	}
	// One connection keeps PRAGMA data_version anchored to a single SQLite handle.
	version.SetMaxOpenConns(1)
	version.SetMaxIdleConns(1)
	if err := changefeed.Trim(ctx, write, changefeed.RemovalLifetime); err != nil {
		return nil, errors.Join(err, version.Close(), read.Close(), write.Close())
	}
	feed := &changefeed.Changes{}
	noteCache := note.NewCache(note.WithDataVersion(version))
	feed.SetPublishHandler(noteCache.Invalidate)
	return &DB{
		historyChanges: revisions.NewCounter[domain.VaultID](),
		write:          write,
		read:           read,
		version:        version,
		frontmatter:    &note.FrontmatterChanges{},
		feed:           feed,
		noteCache:      noteCache,
	}, nil
}

func (d *DB) Close() error {
	var cacheErr error
	if d.noteCache != nil {
		cacheErr = d.noteCache.Close()
	}
	var versionErr error
	if d.version != nil {
		versionErr = d.version.Close()
	}
	readErr := d.read.Close()
	if err := d.write.Close(); err != nil {
		return err
	}
	if readErr != nil {
		return readErr
	}
	if versionErr != nil {
		return versionErr
	}
	return cacheErr
}

// Notes is the note aggregate: its writes, its queries and what the index found wrong in the notes.
func (d *DB) Notes() NoteStore {
	return NoteStore{write: d.write, read: d.read, frontmatter: d.frontmatter, feed: d.feed, cache: d.noteCache}
}

// Chunks is the chunk aggregate: the sources, their chunks and their vectors.
func (d *DB) Chunks() ChunkStore {
	return ChunkStore{write: d.write, read: d.read, feed: d.feed, minimum: &d.minimum, applied: &d.applied}
}

// Feed is the file change feed of each vault and the writes that change it.
func (d *DB) Feed() FeedStore { return FeedStore{read: d.read, changes: d.feed} }

// Vaults is the registry of the vaults and the records the index keeps for each of them.
func (d *DB) Vaults() VaultStore {
	return VaultStore{write: d.write, read: d.read, cache: d.noteCache, feed: d.feed, historyChanges: d.historyChanges}
}

// Maintenance writes, so it takes the pool that is allowed to.
func (d *DB) Maintenance() DatabaseMaintenance { return DatabaseMaintenance{d.write} }

func buildDSN(path string, pos settings) string {
	return buildDSNWithPragmas(path, append(slices.Clone(getPragmas()), pos.synchronous))
}

func writeDSN(path string, pos settings) string { return buildDSN(path, pos) + "&_txlock=immediate" }

func buildDSNWithPragmas(path string, pragmas []string) string {
	q := url.Values{}
	for _, p := range pragmas {
		q.Add("_pragma", p)
	}
	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}
	return path + separator + q.Encode()
}
