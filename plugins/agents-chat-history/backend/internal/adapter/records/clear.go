package records

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
)

// PrepareClear hides the archive and reserves all removed chat IDs in one replacement.
// A missing or damaged catalog is replaced by one that reserves the IDs of the turn files.
func (s Store) PrepareClear(ctx context.Context) error {
	pending, err := s.readStoredCatalog(ctx)
	if errors.Is(err, host.ErrNotExist) || errors.Is(err, conversation.ErrCorrupt) {
		pending, err = encodeCatalog(conversation.Catalog{Revision: 0, Chats: nil, Deleted: map[string]bool{}}), nil
	}
	if err != nil || pending.IsClearing {
		return err
	}
	files, err := s.folder.List(ctx)
	if err != nil {
		return err
	}
	for _, file := range files {
		if id, ok := parseTurnName(file.Name); ok {
			pending.Deleted[id] = true
		}
	}
	for id := range pending.Chats {
		pending.Deleted[id] = true
	}
	clear(pending.Chats)
	pending.Operation = nil
	pending.Revision++
	pending.IsClearing = true
	return s.writeCatalog(ctx, pending)
}

// FinishClear removes the pairs after the host has invalidated the index and provider state.
func (s Store) FinishClear(ctx context.Context) error {
	pending, err := s.readStoredCatalog(ctx)
	if err != nil {
		return err
	}
	if !pending.IsClearing {
		return nil
	}
	files, err := s.folder.List(ctx)
	if err != nil {
		return err
	}
	for _, file := range files {
		if file.Name == catalogFile {
			continue
		}
		if err := s.folder.Delete(ctx, file.Name); err != nil && !errors.Is(err, host.ErrNotExist) {
			return err
		}
	}
	pending.IsClearing = false
	return s.writeCatalog(ctx, pending)
}
