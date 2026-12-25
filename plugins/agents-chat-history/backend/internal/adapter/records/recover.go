package records

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
)

func (s Store) readEmptyCatalog(ctx context.Context) (conversation.Catalog, error) {
	files, err := s.folder.List(ctx)
	if err != nil {
		return conversation.Catalog{}, err
	}
	for _, file := range files {
		if _, ok := parseTurnName(file.Name); ok {
			return conversation.Catalog{}, conversation.ErrCorrupt
		}
	}
	return conversation.Catalog{Revision: 0, Chats: map[string]conversation.Chat{}, Deleted: map[string]bool{}}, nil
}

func (s Store) recoverOperation(ctx context.Context, pending storedCatalog) (conversation.Catalog, error) {
	op := pending.Operation
	if !conversation.IsID(op.ChatID) {
		return conversation.Catalog{}, conversation.ErrCorrupt
	}
	if op.Reference == nil {
		if _, deleted := pending.Deleted[op.ChatID]; !deleted {
			return conversation.Catalog{}, conversation.ErrCorrupt
		}
		if err := s.finishDeletion(ctx, pending); err != nil {
			return conversation.Catalog{}, err
		}
		return pending.decode(), nil
	}
	updated, err := s.recoverTurn(ctx, pending)
	if err != nil {
		return conversation.Catalog{}, err
	}
	if err := s.writeCatalog(ctx, updated); err != nil {
		return conversation.Catalog{}, err
	}
	return updated.decode(), nil
}

func (s Store) recoverTurn(ctx context.Context, pending storedCatalog) (storedCatalog, error) {
	op := pending.Operation
	chat := pending.Chats[op.ChatID]
	if _, deleted := pending.Deleted[op.ChatID]; deleted || op.Position < 0 || op.Position > len(chat.Turns) {
		return storedCatalog{}, conversation.ErrCorrupt
	}
	turn, err := s.ReadTurn(ctx, op.ChatID, op.Position)
	if errors.Is(err, host.ErrNotExist) && op.Position == len(chat.Turns) {
		pending.Operation = nil
		return pending, nil
	}
	if err != nil {
		return storedCatalog{}, err
	}
	if storedReference(turn.Reference) != *op.Reference {
		return storedCatalog{}, conversation.ErrCorrupt
	}
	if turn.Summary.Revision == pending.Revision+1 {
		return pending.applyTurn(turn), nil
	}
	if op.Position < len(chat.Turns) && turn.Summary.Revision == chat.Summary.Revision && chat.Turns[op.Position] == *op.Reference {
		pending.Operation = nil
		return pending, nil
	}
	return storedCatalog{}, conversation.ErrCorrupt
}
