package history

import (
	"context"
	"fmt"
	"time"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
)

// unreferencedAge is how long a content no entry references is kept.
const unreferencedAge = time.Hour

// ContentReferences lists the contents the entries of the history reference.
type ContentReferences interface {
	// ListReferencedHashes returns every referenced hash, the one whose last reference is oldest first.
	ListReferencedHashes(ctx context.Context) ([]string, error)
}

// ContentStore is the folder the trim removes contents from, with the size and time of each.
type ContentStore interface {
	RunLocked(ctx context.Context, run func() error) error
	ListContents(ctx context.Context) ([]historydomain.StoredContent, error)
	RemoveContent(ctx context.Context, hash string) error
}

// OldEntries are the entries of the history by the time they were recorded.
type OldEntries interface {
	RemoveEntriesBefore(ctx context.Context, before time.Time) error
}

// Limits are the limits of the history in force when a trim runs.
type Limits interface {
	GetLimits() historydomain.Limits
}

// TrimContent drops the entries older than the age limit, then contents of the history: those no entry references,
// and past the size limit the oldest ones. The entries within the age stay; a version whose content was dropped
// reads as not kept.
type TrimContent struct {
	references ContentReferences
	entries    OldEntries
	contents   ContentStore
	clock      machineport.Clock
	limits     Limits
}

// TrimContentDeps are the parts the trim reads and drops.
type TrimContentDeps struct {
	References ContentReferences
	Entries    OldEntries
	Contents   ContentStore
	Clock      machineport.Clock
	Limits     Limits
}

// NewTrimContent returns the use case that keeps the history within the limits in force.
func NewTrimContent(deps TrimContentDeps) *TrimContent {
	return &TrimContent{
		references: deps.References, entries: deps.Entries, contents: deps.Contents, clock: deps.Clock, limits: deps.Limits,
	}
}

// Execute removes the entries older than the age limit, then the contents no entry references that are older than
// an hour, then the contents of the oldest versions until the rest fits the size limit.
func (u *TrimContent) Execute(ctx context.Context) error {
	limits := u.limits.GetLimits()
	if limits.Age > 0 {
		if err := u.entries.RemoveEntriesBefore(ctx, u.clock.Now().Add(-limits.Age)); err != nil {
			return fmt.Errorf("trim the history: %w", err)
		}
	}
	return u.contents.RunLocked(ctx, func() error { return u.trimContents(ctx, limits.Size) })
}

func (u *TrimContent) trimContents(ctx context.Context, limit int64) error {
	stored, err := u.contents.ListContents(ctx)
	if err != nil {
		return fmt.Errorf("trim the history: %w", err)
	}
	referenced, err := u.references.ListReferencedHashes(ctx)
	if err != nil {
		return fmt.Errorf("trim the history: %w", err)
	}
	left, err := u.removeOrphans(ctx, stored, referenced)
	if err != nil {
		return err
	}
	total := left.total
	for _, hash := range referenced {
		if total <= limit {
			return nil
		}
		size, ok := left.sizes[hash]
		if !ok {
			continue
		}
		if err := u.contents.RemoveContent(ctx, hash); err != nil {
			return fmt.Errorf("trim the history: %w", err)
		}
		total -= size
	}
	return nil
}

// keptContents are the contents left: the size of each and their sum.
type keptContents struct {
	sizes map[string]int64
	total int64
}

func (u *TrimContent) removeOrphans(ctx context.Context, stored []historydomain.StoredContent, referenced []string) (keptContents, error) {
	isReferenced := make(map[string]bool, len(referenced))
	for _, hash := range referenced {
		isReferenced[hash] = true
	}
	now := u.clock.Now()
	sizes := make(map[string]int64, len(stored))
	var total int64
	for _, content := range stored {
		if !isReferenced[content.Hash] && now.Sub(content.Time) > unreferencedAge {
			if err := u.contents.RemoveContent(ctx, content.Hash); err != nil {
				return keptContents{}, fmt.Errorf("trim the history: %w", err)
			}
			continue
		}
		sizes[content.Hash] = content.Size
		total += content.Size
	}
	return keptContents{sizes: sizes, total: total}, nil
}
