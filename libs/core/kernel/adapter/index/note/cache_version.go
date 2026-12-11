package note

import (
	"context"
	"database/sql"
	"errors"
)

// CacheOption configures a Cache at construction.
type CacheOption func(*Cache)

// WithDataVersion checks SQLite PRAGMA data_version on db before serving cached entries.
// Pass a single-connection pool so PRAGMA data_version tracks changes on one SQLite connection.
func WithDataVersion(db *sql.DB) CacheOption {
	return func(c *Cache) {
		if db != nil {
			c.version = &dataVersionTracker{
				sem: make(chan struct{}, 1),
				db:  db,
			}
		}
	}
}

// Close releases any SQLite connection pinned for data-version checks.
func (c *Cache) Close() error {
	if c == nil || c.version == nil {
		return nil
	}
	return c.version.close()
}

type versionSyncer interface {
	sync(ctx context.Context, cache *Cache) error
	close() error
}

type dataVersionTracker struct {
	sem     chan struct{}
	db      *sql.DB
	conn    *sql.Conn
	version int64
	hasSeen bool
	closed  bool
}

func syncCacheDataVersion(ctx context.Context, cache *Cache) error {
	if cache == nil || cache.version == nil {
		return nil
	}
	return cache.version.sync(ctx, cache)
}

func (t *dataVersionTracker) sync(ctx context.Context, cache *Cache) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case t.sem <- struct{}{}:
	}
	defer func() { <-t.sem }()

	if t.closed {
		return sql.ErrConnDone
	}
	if err := t.ensureConn(ctx, cache); err != nil {
		return err
	}
	var current int64
	if err := t.conn.QueryRowContext(ctx, "PRAGMA data_version").Scan(&current); err != nil {
		if ctx.Err() == nil {
			return errors.Join(err, t.resetConn(cache))
		}
		return err
	}
	if t.hasSeen && current != t.version {
		cache.Invalidate()
	}
	t.version = current
	t.hasSeen = true
	return nil
}

func (t *dataVersionTracker) ensureConn(ctx context.Context, cache *Cache) error {
	if t.conn != nil {
		return nil
	}
	conn, err := t.db.Conn(ctx)
	if err != nil {
		return err
	}
	if t.hasSeen {
		cache.Invalidate()
		t.hasSeen = false
	}
	t.conn = conn
	return nil
}

func (t *dataVersionTracker) resetConn(cache *Cache) error {
	conn := t.conn
	t.conn = nil
	if t.hasSeen {
		cache.Invalidate()
		t.hasSeen = false
	}
	if conn == nil {
		return nil
	}
	return conn.Close()
}

func (t *dataVersionTracker) close() error {
	t.sem <- struct{}{}
	defer func() { <-t.sem }()

	t.closed = true
	conn := t.conn
	t.conn = nil
	if conn == nil {
		return nil
	}
	return conn.Close()
}
