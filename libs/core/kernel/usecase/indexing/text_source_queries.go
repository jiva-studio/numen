package indexing

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// SourceRecords answers what the index recorded about each file when it last read
// it, in shapes that are not sources.
type SourceRecords interface {
	GetFileStats(ctx context.Context, vaultID domain.VaultID, kind domain.SourceKind) (map[string]domain.FileStat, error)
	GetRecognizedSources(ctx context.Context, vaultID domain.VaultID, kind domain.SourceKind) ([]source.Text, error)
}

// RemovalLookup answers what the index holds about the sources at and under a
// path that left the vault: where each sat, the text it was read with, and what
// recognizes it at another path.
type RemovalLookup interface {
	MoveKeys
	GetSourcesUnder(ctx context.Context, vaultID domain.VaultID, path string) ([]domain.FileStat, error)
	GetSourceText(ctx context.Context, vaultID domain.VaultID, path string) (source.Text, bool, error)
}

// SourceBacklog answers which sources of one kind still need their text cut.
type SourceBacklog interface {
	GetUnchunkedSources(ctx context.Context, vaultID domain.VaultID, kind domain.SourceKind, limit int) ([]string, error)
	// A recipe ending in a slash accepts all sizes of that reader.
	GetSourcesWithOtherRecipe(ctx context.Context, vaultID domain.VaultID, kind domain.SourceKind, recipes []string, limit int) ([]string, error)
}
