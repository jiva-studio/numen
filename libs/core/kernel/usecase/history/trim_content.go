package history

import (
	"context"
	"fmt"
	"time"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
)

// unreferencedAge is how long a content no entry references is kept. The windows and the command line share the
// index, and another process may have kept a content whose entry it has not added yet.
const unreferencedAge = time.Hour

// ContentReferences lists the contents the entries of the history reference.
type ContentReferences interface {
	// ListReferencedHashes returns every referenced hash, the one whose last reference is oldest first.
	ListReferencedHashes(ctx context.Context) ([]string, error)
}

// ContentStore holds the contents of the history.
type ContentStore interface {
	ListContents(ctx context.Context) ([]historydomain.StoredContent, error)
	RemoveContent(ctx context.Context, hash string) error
}

// TrimContent drops contents of the history: those no entry references, and past the limit the oldest ones. The
// entries stay; a version whose content was dropped reads as not kept.
type TrimContent struct {
	references ContentReferences
	contents   ContentStore
	clock      machineport.Clock
	limit      int64
}

// NewTrimContent returns the use case that keeps the contents within limit bytes.
func NewTrimContent(references ContentReferences, contents ContentStore, clock machineport.Clock, limit int64) *TrimContent {
	return &TrimContent{references: references, contents: contents, clock: clock, limit: limit}
}

// Execute removes the contents no entry references that are older than an hour, then the contents of the oldest
// versions until the rest fits the limit.
func (u *TrimContent) Execute(ctx context.Context) error {
	stored, err := u.contents.ListContents(ctx)
	if err != nil {
		return fmt.Errorf("trim the history: %w", err)
	}
	referenced, err := u.references.ListReferencedHashes(ctx)
	if err != nil {
		return fmt.Errorf("trim the history: %w", err)
	}
	left, err := u.removeUnreferenced(ctx, stored, referenced)
	if err != nil {
		return err
	}
	total := left.total
	for _, hash := range referenced {
		if total <= u.limit {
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

// removeUnreferenced removes the old contents no entry references and returns the contents left.
func (u *TrimContent) removeUnreferenced(ctx context.Context, stored []historydomain.StoredContent, referenced []string) (keptContents, error) {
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
