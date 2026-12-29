package indexing

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/markdown"

	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// MoveKeys reads what the index recorded to recognize the sources at the paths at
// another path. A path the index holds nothing at is absent from the answer.
type MoveKeys interface {
	GetMoveKeys(ctx context.Context, vaultID domain.VaultID, paths []string) ([]source.FileKey, error)
}

type sourceMover interface {
	MoveSources(ctx context.Context, vaultID domain.VaultID, from, to string) error
}

type moveFollower struct {
	keys   MoveKeys
	mover  sourceMover
	reader vaultport.VaultReader
}

func (f moveFollower) follow(ctx context.Context, v domain.Vault, vanished []string, added []domain.FileStat) ([]source.Move, error) {
	if len(vanished) == 0 || len(added) == 0 {
		return nil, nil
	}
	recorded, err := f.keys.GetMoveKeys(ctx, v.ID, vanished)
	if err != nil {
		return nil, fmt.Errorf("read the index: %w", err)
	}
	if len(recorded) == 0 {
		return nil, nil
	}
	found, err := f.readKeys(ctx, recorded, added)
	if err != nil {
		return nil, err
	}
	moves := source.MatchMoves(recorded, found)
	for _, move := range moves {
		if err := f.mover.MoveSources(ctx, v.ID, move.From, move.To); err != nil {
			return nil, fmt.Errorf("move %s to %s: %w", move.From, move.To, err)
		}
	}
	return moves, nil
}

func (f moveFollower) readKeys(ctx context.Context, recorded []source.FileKey, added []domain.FileStat) ([]source.FileKey, error) {
	out := make([]source.FileKey, 0, len(added))
	for _, ref := range added {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		key := source.FileKey{Path: ref.Path, Kind: ref.Kind, Size: ref.Size, Hash: ref.Hash}
		if key.Hash == "" && isMatchable(recorded, ref) {
			// A file that cannot be read keeps no identifier and no hash, so it pairs
			// with nothing; the pass that indexes it reports the failure.
			key = f.readKey(ctx, key)
		}
		out = append(out, key)
	}
	return out, nil
}

func isMatchable(recorded []source.FileKey, ref domain.FileStat) bool {
	return slices.ContainsFunc(recorded, func(key source.FileKey) bool {
		return key.Kind == ref.Kind && (key.ID != "" || (key.Hash != "" && key.Size == ref.Size))
	})
}

func (f moveFollower) readKey(ctx context.Context, key source.FileKey) source.FileKey {
	if key.Kind == domain.KindNote {
		raw, err := f.reader.Read(ctx, key.Path)
		if err != nil {
			return key
		}
		key.Hash = domain.HashContent(raw)
		key.ID = markdown.Parse(domain.FileStat{Path: key.Path, Kind: key.Kind, Size: key.Size}, raw).ID
		return key
	}
	hash, err := hashStream(ctx, f.reader, key.Path)
	if err != nil {
		return key
	}
	key.Hash = hash
	return key
}

func hashStream(ctx context.Context, reader vaultport.VaultReader, path string) (_ string, err error) {
	file, err := reader.Open(ctx, path)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	return domain.HashReader(file)
}
