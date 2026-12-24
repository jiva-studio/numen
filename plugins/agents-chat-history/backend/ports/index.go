package ports

import (
	"context"
	"crypto/sha256"
	"time"
)

// Index owns the chat collection of each open vault. Open returns its current
// generation. Clear invalidates outstanding writes and is safe to repeat.
type Index interface {
	Open(ctx context.Context, vaultID string) (uint64, error)
	Clear(ctx context.Context, vaultID string) error
	Publish(ctx context.Context, update Publication) error
}

// Publication replaces a chat when BaseRevision is zero. A delta replaces
// only the supplied selectors at the given base revision.
type Publication struct {
	VaultID      string
	ChatID       string
	Generation   uint64
	BaseRevision uint64
	Revision     uint64
	IsDeleted    bool
	Fragments    []Fragment
}

// Fragment addresses one UTF-8 byte range of a title or visible message.
// A title has an empty selector and run ID and a turn of -1.
type Fragment struct {
	Selector string
	RunID    string
	Turn     int
	Author   string
	At       time.Time
	Revision uint64
	Start    int
	Text     string
	Hash     [sha256.Size]byte
}

// Locator identifies a range for a fresh read from the authoritative archive.
type Locator struct {
	ChatID     string
	Generation uint64
	Revision   uint64
	Selector   string
	Start      int
	Length     int
	Hash       [sha256.Size]byte
}
