// Package renames tells a pull where the person moved the files of the vault since the last push.
package renames

import (
	"bytes"
	"context"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

// Finder finds the records whose file has another path in the vault.
type Finder interface {
	Execute(ctx context.Context, id domain.VaultID, records []transfer.FileRecord) ([]transfer.Move, error)
}

// Renames is the moved files of one pull of one vault. It looks for them once, at the first file asked for.
type Renames struct {
	finder  Finder
	vault   domain.VaultID
	table   *transfer.Table
	moves   map[string]transfer.Move
	isFound bool
}

// New returns the moved files of one pull over the records of the vault.
func New(finder Finder, vault domain.VaultID, table *transfer.Table) *Renames {
	return &Renames{finder: finder, vault: vault, table: table, moves: map[string]transfer.Move{}, isFound: false}
}

// Find returns the path the file of the record has now, and false for a file that did not move from the path of the
// record or whose new path another record holds.
func (r *Renames) Find(ctx context.Context, record transfer.FileRecord) (string, bool, error) {
	if !r.isFound {
		moves, err := r.finder.Execute(ctx, r.vault, r.table.List())
		if err != nil {
			return "", false, err
		}
		for _, move := range moves {
			r.moves[string(move.Record.FileID)] = move
		}
		r.isFound = true
	}
	move, isMoved := r.moves[string(record.FileID)]
	if !isMoved || move.Record.Path != record.Path || r.isTaken(record.FileID, move.To) {
		return "", false, nil
	}
	return move.To, true, nil
}

func (r *Renames) isTaken(fileID []byte, filePath string) bool {
	return slices.ContainsFunc(r.table.List(), func(one transfer.FileRecord) bool {
		return !bytes.Equal(one.FileID, fileID) && note.GetPathKey(one.Path) == note.GetPathKey(filePath)
	})
}
