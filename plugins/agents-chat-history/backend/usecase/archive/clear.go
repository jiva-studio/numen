package archive

import (
	"context"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

// PrepareClear invalidates live turns and stops publication while the catalog is being cleared.
func (v *Vaults) PrepareClear(ctx context.Context, id string) error {
	return clearVault(ctx, v, id, true)
}

// FinishClear makes the emptied archive visible to all windows.
func (v *Vaults) FinishClear(ctx context.Context, id string) error {
	return clearVault(ctx, v, id, false)
}

func clearVault(ctx context.Context, v *Vaults, id string, prepare bool) error {
	a := v.GetArchive(ctx, id)
	v.mu.Lock()
	q := v.queues[id]
	v.mu.Unlock()
	if q != nil {
		q.mu.Lock()
		defer q.mu.Unlock()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	store, ok := a.records.(ports.StoreCleanup)
	if !ok {
		return conversation.ErrConflict
	}
	if prepare {
		if err := store.PrepareClear(ctx); err != nil {
			return err
		}
		clear(a.active)
	} else if err := store.FinishClear(ctx); err != nil {
		return err
	}
	if q != nil {
		q.clearStatus = clearNone
		if prepare {
			q.clearStatus = clearInProgress
		}
		q.setGeneration(0)
	}
	a.notify()
	return nil
}
