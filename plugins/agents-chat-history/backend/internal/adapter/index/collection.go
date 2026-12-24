// Package index publishes chat sources through the host's collection client.
package index

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	if update.IsDeleted {
		return c.publishSource(ctx, update, ports.Source{ID: "", RunID: "", Ordinal: -1, Name: "", Hash: [sha256.Size]byte{}})
	}
	for _, source := range update.Sources {
		if err := c.publishSource(ctx, update, source); err != nil {
			return err
		}
	}
	return nil
}

func (c Collection) publishSource(ctx context.Context, update ports.Publication, source ports.Source) error {
	var hash string
	if !update.IsDeleted {
		hash = hex.EncodeToString(source.Hash[:])
	}
	err := c.client.Publish(ctx, domain.VaultID(update.VaultID), host.CollectionSource{
		ID: source.ID, GroupID: update.ChatID, Kind: "chat", Generation: update.Generation, Revision: update.Revision,
		Name: source.Name, TextHash: hash, IsGroupDeleted: update.IsDeleted, RunID: source.RunID, Ordinal: source.Ordinal,
	})
	if errors.Is(err, host.ErrCollectionChanged) {
		return conversation.ErrConflict
	}
	return err
}
