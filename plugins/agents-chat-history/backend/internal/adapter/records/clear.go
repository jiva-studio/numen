package records

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
)

// PrepareClear hides the archive and reserves all removed chat IDs in one replacement.
func (s Store) PrepareClear(ctx context.Context) error {
	catalog, err := s.ReadCatalog(ctx)
	if errors.Is(err, conversation.ErrConflict) {
		return nil
	}
	if err != nil {
		return err
	}
	for id := range catalog.Chats {
		catalog.Deleted[id] = true
	}
	clear(catalog.Chats)
	catalog.Revision++
	pending := encodeCatalog(catalog)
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
	for id := range pending.Deleted {
		pending.Deleted[id] = true
	}
	pending.IsClearing = false
	return s.writeCatalog(ctx, pending)
}
