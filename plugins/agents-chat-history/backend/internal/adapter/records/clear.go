package records

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
)

// PrepareClear hides the archive and reserves all removed chat IDs in one replacement.
// A missing or damaged catalog is replaced by one that reserves the IDs of the files.
func (s Store) PrepareClear(ctx context.Context) error {
	pending, err := readStoredCatalog(ctx, s.folder)
	if isMissing(err) {
		pending, err = encodeCatalog(createCatalog()), nil
	}
	if err != nil || pending.IsClearing {
		return err
	}
	files, err := s.folder.List(ctx)
	if err != nil {
		return err
	}
	for _, file := range files {
		if found, isChat := parseFileName(file.Name); isChat {
			pending.Deleted[found.chatID] = true
		}
	}
	for id := range pending.Chats {
		pending.Deleted[id] = true
	}
	clear(pending.Chats)
	clear(pending.Waits)
	pending.Deleting = ""
	pending.Revision++
	pending.IsClearing = true
	return writeCatalog(ctx, s.folder, pending)
}

// FinishClear removes the files of the chats after the host has invalidated the index and provider state. The setting
// of how long chats are kept stays.
func (s Store) FinishClear(ctx context.Context) error {
	pending, err := readStoredCatalog(ctx, s.folder)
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
		if file.Name == catalogFile || file.Name == retentionFile {
			continue
		}
		if err := deleteFile(ctx, s.folder, file.Name); err != nil {
			return err
		}
	}
	pending.IsClearing = false
	return writeCatalog(ctx, s.folder, pending)
}

// DeleteChat hides the chat before removing its files.
func (s Store) DeleteChat(ctx context.Context, catalog conversation.Catalog, id string) error {
	pending := encodeCatalog(catalog)
	pending.Deleting = id
	if err := writeCatalog(ctx, s.folder, pending); err != nil {
		return err
	}
	return s.finishDeletion(ctx, pending)
}

func (s Store) finishDeletion(ctx context.Context, pending storedCatalog) error {
	files, err := s.folder.List(ctx)
	if err != nil {
		return err
	}
	for _, file := range files {
		if found, isChat := parseFileName(file.Name); isChat && found.chatID == pending.Deleting {
			if err := deleteFile(ctx, s.folder, file.Name); err != nil {
				return err
			}
		}
	}
	pending.Deleting = ""
	return writeCatalog(ctx, s.folder, pending)
}

func deleteFile(ctx context.Context, folder Folder, name string) error {
	if err := folder.Delete(ctx, name); err != nil && !errors.Is(err, host.ErrNotExist) {
		return err
	}
	return nil
}
