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

// Publication contains the changes to one chat at a catalog revision.
type Publication struct {
	VaultID    string
	ChatID     string
	Generation uint64
	Revision   uint64
	IsDeleted  bool
	Sources    []Source
}

// Source identifies a message or the chat name. A name uses the chat ID.
type Source struct {
	ID      string
	RunID   string
	Ordinal int
	Name    string
	Hash    [sha256.Size]byte
}

// Locator identifies the exact content requested from the archive.
type Locator struct {
	ChatID     string
	Generation uint64
	SourceID   string
	Hash       [sha256.Size]byte
}

type SourceText struct {
	Text    string
	Title   string
	Author  string
	At      time.Time
	Ordinal int
	RunID   string
}
