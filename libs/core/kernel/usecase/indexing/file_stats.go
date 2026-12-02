package indexing

import (
	"context"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// FileStats reads what the index recorded of each note of a vault, keyed by
// path, so a scan can decide what to reparse without reading anything, and what
// recognizes a note found at another path.
type FileStats interface {
	GetFileStats(ctx context.Context, vaultID domain.VaultID) (map[string]domain.FileStat, error)
	MoveKeys
}
