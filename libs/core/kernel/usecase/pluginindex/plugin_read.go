package pluginindex

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// ReadPluginSource verifies the published source before and after the owner's read.
func (u *PluginSources) ReadPluginSource(ctx context.Context, v domain.Vault, path, hash string) (source.PluginText, error) {
	key, ok := source.ParsePluginPath(path)
	if !ok || hash == "" {
		return source.PluginText{}, source.ErrPluginSourceUnavailable
	}
	scope := collectionScope{vaultID: v.ID, owner: key.Owner, collection: key.Collection}
	u.mu.Lock()
	state, exists := u.active[scope]
	u.mu.Unlock()
	if exists && state.generation == 0 {
		return source.PluginText{}, source.ErrPluginSourceUnavailable
	}
	if err := u.verifySource(ctx, v.ID, path, hash); err != nil {
		return source.PluginText{}, err
	}
	text, err := u.read(ctx, v, key, state.generation, hash)
	if err != nil {
		return source.PluginText{}, err
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	current := u.active[scope].generation
	if current == 0 || state.generation != 0 && current != state.generation {
		return source.PluginText{}, source.ErrPluginSourceUnavailable
	}
	if err := u.verifySource(ctx, v.ID, path, hash); err != nil {
		return source.PluginText{}, err
	}
	return text, nil
}

func (u *PluginSources) verifySource(ctx context.Context, id domain.VaultID, path, hash string) error {
	unchanged, err := u.isUnchanged(ctx, id, path, hash)
	if err != nil {
		return err
	}
	if !unchanged {
		return source.ErrPluginSourceUnavailable
	}
	return nil
}

func (u *PluginSources) read(ctx context.Context, v domain.Vault, key source.PluginKey, generation uint64, hash string) (source.PluginText, error) {
	text, err := u.reader.Read(ctx, v, key, generation, hash)
	if err != nil {
		return source.PluginText{}, err
	}
	value := text.Text
	if key.GroupID == key.SourceID {
		value = text.Title
	}
	if value == "" || !hasHash(value, hash) {
		return source.PluginText{}, source.ErrPluginSourceUnavailable
	}
	return text, nil
}
