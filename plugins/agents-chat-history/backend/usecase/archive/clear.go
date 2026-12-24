package archive

import (
	"context"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

// PrepareClear invalidates live turns and stops publication before the host clears the index.
func (v *Vaults) PrepareClear(ctx context.Context, id string) error {
	a := v.GetArchive(ctx, id)
	v.mu.Lock()
	q := v.queues[id]
	v.mu.Unlock()
	if q != nil {
		q.mu.Lock()
		defer q.mu.Unlock()
		q.setGeneration(0)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	store, ok := a.records.(ports.StoreCleanup)
	if !ok {
		return conversation.ErrConflict
	}
	if err := store.PrepareClear(ctx); err != nil {
		return err
	}
	clear(a.active)
	return nil
}

// FinishClear makes the emptied archive visible to all windows.
func (v *Vaults) FinishClear(ctx context.Context, id string) error {
	a := v.GetArchive(ctx, id)
	a.mu.Lock()
	defer a.mu.Unlock()
	store, ok := a.records.(ports.StoreCleanup)
	if !ok {
		return conversation.ErrConflict
	}
	if err := store.FinishClear(ctx); err != nil {
		return err
	}
	a.notify()
	return nil
}
