package hostsearch

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type Collections struct {
	store *chunk.Collections
}

func NewCollections(store *chunk.Collections) *Collections {
	return &Collections{store: store}
}

func (c *Collections) SetCollectionEnabled(ctx context.Context, vault domain.VaultID, owner, collection string, enabled bool) (int64, error) {
	scope, err := c.store.SetEnabled(ctx, vault, owner, collection, enabled)
	return scope.Generation, getCollectionError(err)
}

func (c *Collections) PublishCollectionSource(ctx context.Context, vault domain.VaultID, owner string, source plugin.CollectionSource) error {
	scope := chunk.CollectionScope{VaultID: vault, PluginID: owner, Collection: source.Collection, Generation: source.Generation}
	passages := make([]chunk.CollectionPassage, len(source.Passages))
	for i, p := range source.Passages {
		passages[i] = chunk.CollectionPassage(p)
	}
	return getCollectionError(c.store.Publish(ctx, scope, chunk.CollectionSource{
		ID: source.ID, Kind: "chat", Revision: source.Revision, BaseRevision: source.BaseRevision, Passages: passages,
	}))
}

func getCollectionError(err error) error {
	switch {
	case errors.Is(err, chunk.ErrInvalidCollection):
		return plugin.ErrInvalidQuery
	case errors.Is(err, chunk.ErrCollectionChanged):
		return plugin.ErrCollectionChanged
	default:
		return err
	}
}
