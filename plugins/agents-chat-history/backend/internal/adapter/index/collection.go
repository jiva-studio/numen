// Package index publishes visible chat passages through the host's collection client.
package index

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

type Collection struct {
	client *host.CollectionClient
}

func New(client *host.CollectionClient) Collection {
	return Collection{client: client}
}

func (c Collection) Open(ctx context.Context, vaultID string) (uint64, error) {
	return c.client.SetEnabled(ctx, domain.VaultID(vaultID), true)
}

func (c Collection) Clear(ctx context.Context, vaultID string) error {
	_, err := c.client.SetEnabled(ctx, domain.VaultID(vaultID), false)
	return err
}

func (c Collection) Publish(ctx context.Context, update ports.Publication) error {
	if err := validateGroups(update.Fragments); err != nil {
		return err
	}
	passages := make([]host.CollectionPassage, len(update.Fragments))
	for i, p := range update.Fragments {
		passages[i] = host.CollectionPassage{
			Selector: p.Selector, GroupID: p.RunID, Ordinal: p.Turn, Author: p.Author,
			At: p.At, Start: int64(p.Start), Text: p.Text,
		}
	}
	err := c.client.Publish(ctx, domain.VaultID(update.VaultID), host.CollectionSource{
		ID: update.ChatID, Kind: "chat", Generation: update.Generation, Revision: update.Revision,
		BaseRevision: update.BaseRevision, Passages: passages,
	})
	if errors.Is(err, host.ErrCollectionChanged) {
		return conversation.ErrConflict
	}
	return err
}
