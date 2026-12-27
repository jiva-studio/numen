// Package changes follows the file change feed of a vault for a plugin: it reads the changes after
// the cursor the plugin keeps in its store folder of the vault, passes them to the plugin in batches,
// and moves the cursor on once a batch is applied.
//
// A change is delivered at least once: a batch whose apply failed, or whose cursor was not written,
// is read again. An apply sets the state a change describes, so applying a batch twice leaves what
// applying it once does.
package changes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

// Store is the plugin's folder of the store of one vault.
type Store interface {
	Read(ctx context.Context, name string) ([]byte, error)
	Write(ctx context.Context, name string, content []byte) error
}

// Source is the feed of one vault and the file of the plugin's store folder of that vault the cursor
// is kept in.
type Source struct {
	Feed       host.FileChangeLister
	Store      Store
	CursorFile string
}

// Apply brings the plugin's state up to one batch of changes, in the order of their numbers.
type Apply func(ctx context.Context, batch []host.FileChange) error

// Review rebuilds the plugin's state from the vault as it is: the feed cannot continue from the
// cursor, because the plugin has none yet, the index was built anew or the events include
// file.removed and the cursor is older than the removals the feed keeps. The changes made during a
// review come in the next batches.
type Review func(ctx context.Context) error

// ErrReset is a feed that reset while ReadAll read it.
var ErrReset = errors.New("the file change feed reset while it was read")

// ReadAll reads the feed from its start and passes a file.added change of every file the vault holds to
// apply, a page at a time. It returns the end of the feed before the first page, so the changes made during the
// read come after the cursor; a file added during the read can come again. The files of the pages applied before
// an error are only a part of the vault.
func ReadAll(ctx context.Context, feed host.FileChangeLister, apply Apply) (host.FileChangeCursor, error) {
	added := []string{host.EventFileAdded}
	head, err := readPage(ctx, feed, host.FileChangeCursor{}, added)
	if err != nil {
		return host.FileChangeCursor{}, err
	}
	cursor := host.FileChangeCursor{FeedID: head.Next.FeedID, Seq: 0}
	for {
		page, err := readPage(ctx, feed, cursor, added)
		if err != nil {
			return host.FileChangeCursor{}, err
		}
		if page.IsReset {
			return host.FileChangeCursor{}, ErrReset
		}
		if len(page.Changes) > 0 {
			if err := apply(ctx, page.Changes); err != nil {
				return host.FileChangeCursor{}, err
			}
		}
		if !page.HasMore {
			return head.Next, nil
		}
		cursor = page.Next
	}
}

func readPage(ctx context.Context, feed host.FileChangeLister, since host.FileChangeCursor, events []string) (host.FileChangePage, error) {
	page, err := feed.ListFileChanges(ctx, host.FileChangeQuery{Since: since, Events: events, Limit: 0})
	if err != nil {
		return host.FileChangePage{}, fmt.Errorf("read the file changes: %w", err)
	}
	return page, nil
}

// Follow reads the changes of the events after the cursor of the source up to the end of the feed.
// The cursor is written after each batch is applied and after a review; an error of apply or review
// leaves the cursor where it was and is returned.
func Follow(ctx context.Context, from Source, events []string, apply Apply, review Review) error {
	cursor, err := ReadCursor(ctx, from)
	if err != nil {
		return err
	}
	f := &follower{from: from, events: events, apply: apply, review: review, isReviewed: false}
	for {
		page, err := f.readBatch(ctx, cursor)
		if err != nil {
			return err
		}
		if page.Next != cursor {
			if err := writeCursor(ctx, from, page.Next); err != nil {
				return err
			}
			cursor = page.Next
		}
		if !page.IsReset && !page.HasMore {
			return nil
		}
	}
}

// follower is one run of Follow. isReviewed is true once the run reviewed.
type follower struct {
	from       Source
	events     []string
	apply      Apply
	review     Review
	isReviewed bool
}

func (f *follower) readBatch(ctx context.Context, cursor host.FileChangeCursor) (host.FileChangePage, error) {
	page, err := readPage(ctx, f.from.Feed, cursor, f.events)
	if err != nil {
		return host.FileChangePage{}, err
	}
	switch {
	case page.IsReset && f.isReviewed:
		return host.FileChangePage{}, errors.New("the file change feed reset again after a review")
	case page.IsReset:
		f.isReviewed = true
		return page, f.review(ctx)
	case len(page.Changes) > 0:
		return page, f.apply(ctx, page.Changes)
	}
	return page, nil
}

// ReadCursor returns the cursor kept in the store, the zero cursor when there is none or the file
// holds no cursor.
func ReadCursor(ctx context.Context, from Source) (host.FileChangeCursor, error) {
	content, err := from.Store.Read(ctx, from.CursorFile)
	if errors.Is(err, host.ErrNotExist) {
		return host.FileChangeCursor{}, nil
	}
	if err != nil {
		return host.FileChangeCursor{}, fmt.Errorf("read %s: %w", from.CursorFile, err)
	}
	return parseCursor(content), nil
}

func parseCursor(content []byte) host.FileChangeCursor {
	var cursor host.FileChangeCursor
	if json.Unmarshal(content, &cursor) != nil {
		return host.FileChangeCursor{}
	}
	return cursor
}

// Forget drops the cursor kept in the store, so the next Follow reviews.
func Forget(ctx context.Context, from Source) error {
	return writeCursor(ctx, from, host.FileChangeCursor{})
}

func writeCursor(ctx context.Context, from Source, cursor host.FileChangeCursor) error {
	content, err := json.Marshal(cursor)
	if err != nil {
		return err
	}
	if err := from.Store.Write(ctx, from.CursorFile, content); err != nil {
		return fmt.Errorf("write %s: %w", from.CursorFile, err)
	}
	return nil
}
