package records

import (
	"context"
	"fmt"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
)

func (s Store) recoverCatalogue(ctx context.Context) (conversation.Catalogue, error) {
	files, err := s.folder.List(ctx)
	if err != nil {
		return conversation.Catalogue{}, err
	}
	found := conversation.Catalogue{Revision: 0, Chats: map[string]conversation.Chat{}, Deleted: map[string]bool{}}
	if err := s.readDeletions(ctx, files, &found); err != nil {
		return conversation.Catalogue{}, err
	}
	if err := s.readTurns(ctx, files, &found); err != nil {
		return conversation.Catalogue{}, err
	}
	if len(files) == 0 {
		return found, nil
	}
	if err := s.beginWrite(ctx); err != nil {
		return conversation.Catalogue{}, err
	}
	for id := range found.Deleted {
		if err := s.removeFiles(ctx, id); err != nil {
			return conversation.Catalogue{}, err
		}
	}
	if err := s.finishWrite(ctx, found); err != nil {
		return conversation.Catalogue{}, err
	}
	return found, nil
}

func (s Store) readTurns(ctx context.Context, files []host.StoreFile, found *conversation.Catalogue) error {
	for _, file := range files {
		id, position, ok := parseTurnName(file.Name)
		if !ok || found.Deleted[id] {
			continue
		}
		turn, err := s.ReadTurn(ctx, id, position, false)
		if err != nil {
			return err
		}
		chat := found.Chats[id]
		if position != len(chat.Turns) {
			return fmt.Errorf("%w: missing turn in %s", conversation.ErrCorrupt, id)
		}
		chat.Summary = turn.Summary
		chat.Turns = append(chat.Turns, turn.Reference)
		found.Chats[id] = chat
		found.Revision = max(found.Revision, turn.Summary.Revision)
	}
	return nil
}

func (s Store) readDeletions(ctx context.Context, files []host.StoreFile, found *conversation.Catalogue) error {
	for _, file := range files {
		id, ok := strings.CutPrefix(file.Name, "deleted-")
		if !ok || !conversation.IsID(id) {
			continue
		}
		revision, err := readValue[uint64](ctx, s.folder, file.Name)
		if err != nil {
			return err
		}
		found.Revision = max(found.Revision, revision)
		found.Deleted[id] = true
	}
	return nil
}
