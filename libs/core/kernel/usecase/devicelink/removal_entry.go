package devicelink

import (
	"context"
	"errors"
	"fmt"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/keyentry"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
)

// removalEntry is the entry of the key store that keeps the revokes of a revokeStore across a restart of the app: text is what it
// holds once it was read, and failure why it could not be read. With no key store the revokes stay in memory.
type removalEntry struct {
	keys    func() pluginport.KeyStore
	text    string
	isRead  bool
	failure error
}

func (e *removalEntry) getStore() pluginport.KeyStore {
	if e.keys == nil {
		return nil
	}
	return e.keys()
}

func (e *removalEntry) read(ctx context.Context) {
	store := e.getStore()
	if store == nil || e.isRead {
		return
	}
	text, err := store.GetKey(ctx, keyentry.WaitingRemovals)
	if err != nil && !errors.Is(err, plugindomain.ErrNoKey) {
		e.failure = fmt.Errorf("%w: read the removals of devices: %w", identitydomain.ErrKeyStore, err)
		return
	}
	e.text, e.isRead, e.failure = text, true, nil
}

func (e *removalEntry) write(ctx context.Context, text string) error {
	store := e.getStore()
	if store == nil || (e.isRead && text == e.text) {
		return nil
	}
	if !e.isRead {
		return e.failure
	}
	if text == "" {
		return e.erase(ctx)
	}
	if err := store.SetKey(ctx, keyentry.WaitingRemovals, text); err != nil {
		return fmt.Errorf("%w: keep the removals of devices: %w", identitydomain.ErrKeyStore, err)
	}
	e.text = text
	return nil
}

func (e *removalEntry) erase(ctx context.Context) error {
	store := e.getStore()
	if store == nil {
		return nil
	}
	if err := store.DeleteKey(ctx, keyentry.WaitingRemovals); err != nil && !errors.Is(err, plugindomain.ErrNoKey) {
		return fmt.Errorf("%w: erase the removals of devices: %w", identitydomain.ErrKeyStore, err)
	}
	e.text, e.isRead, e.failure = "", true, nil
	return nil
}

func (s *revokeStore) loadRemovalsLocked(ctx context.Context) {
	if s.entry.isRead {
		return
	}
	s.entry.read(ctx)
	kept, isKept := identitydomain.ParseWaitingRemovals(s.entry.text)
	if !isKept {
		return
	}
	s.removals = restoreRemovalList(kept)
	if len(s.removals.pending) > 0 {
		s.notifyLocked()
	}
}

func (s *revokeStore) saveRemovalsLocked(ctx context.Context) error {
	return s.entry.write(ctx, s.removals.encode())
}
