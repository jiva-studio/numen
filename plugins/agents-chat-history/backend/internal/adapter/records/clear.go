package records

import (
	"context"
	"errors"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
)

const clearing = "clearing"

// PrepareClear blocks catalog reads and writes across a restart until cleanup succeeds.
func (s Store) PrepareClear(ctx context.Context) error {
	if err := s.folder.Write(ctx, privateFile, []byte("1")); err != nil {
		return err
	}
	return s.folder.Write(ctx, pendingFile, []byte(clearing))
}

// FinishClear retains the identifiers of removed chats and a monotonic revision.
func (s Store) FinishClear(ctx context.Context) error {
	marker, err := s.folder.Read(ctx, pendingFile)
	if errors.Is(err, host.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if string(marker) != clearing {
		return conversation.ErrConflict
	}
	files, err := s.folder.List(ctx)
	if err != nil {
		return err
	}
	catalog, err := s.getClearedCatalog(ctx, files)
	if err != nil {
		return err
	}
	if err := s.removeContents(ctx, files); err != nil {
		return err
	}
	return s.finishWrite(ctx, catalog)
}

func (s Store) getClearedCatalog(ctx context.Context, files []host.StoreFile) (conversation.Catalog, error) {
	catalog := conversation.Catalog{Revision: 0, Chats: map[string]conversation.Chat{}, Deleted: map[string]bool{}}
	if err := s.readDeletions(ctx, files, &catalog); err != nil {
		return conversation.Catalog{}, err
	}
	if err := s.readTurns(ctx, files, &catalog); err != nil {
		return conversation.Catalog{}, err
	}
	catalog.Revision++
	for id := range catalog.Chats {
		if err := writeValue(ctx, s.folder, getDeletionName(id), catalog.Revision); err != nil {
			return conversation.Catalog{}, err
		}
		catalog.Deleted[id] = true
	}
	clear(catalog.Chats)
	return catalog, nil
}

func (s Store) removeContents(ctx context.Context, files []host.StoreFile) error {
	for _, file := range files {
		if file.Name == privateFile || file.Name == pendingFile || strings.HasPrefix(file.Name, "deleted-") {
			continue
		}
		if err := s.folder.Delete(ctx, file.Name); err != nil {
			return err
		}
	}
	return nil
}
