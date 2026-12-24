package chunk

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func (c *Collections) SetCollectionEnabled(ctx context.Context, vault domain.VaultID, owner, collection string, enabled bool) (int64, error) {
	scope, err := c.SetEnabled(ctx, vault, owner, collection, enabled)
	return scope.Generation, getCollectionError(err)
}

func (c *Collections) PublishCollectionSource(ctx context.Context, vault domain.VaultID, owner string, source plugin.CollectionSource) error {
	scope := CollectionScope{VaultID: vault, PluginID: owner, Collection: source.Collection, Generation: source.Generation}
	passages := make([]CollectionPassage, len(source.Passages))
	for i, p := range source.Passages {
		passages[i] = CollectionPassage(p)
	}
	return getCollectionError(c.Publish(ctx, scope, CollectionSource{
		ID: source.ID, Kind: source.Kind, Revision: source.Revision, BaseRevision: source.BaseRevision, Passages: passages,
	}))
}

func getCollectionError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidCollection):
		return plugin.ErrInvalidQuery
	case errors.Is(err, ErrCollectionChanged):
		return plugin.ErrCollectionChanged
	default:
		return err
	}
}
