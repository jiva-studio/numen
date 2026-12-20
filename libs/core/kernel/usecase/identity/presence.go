package identity

import "context"

// IsPresent reports whether this device has an identity, or keeps the pending join of a restored one. A key store that cannot be
// read counts as holding an identity.
func (a *Account) IsPresent(ctx context.Context) bool {
	store := a.stores.keys()
	if store == nil {
		return false
	}
	_, err := store.GetKey(ctx, keyName)
	if err == nil || !isNoKey(err) {
		return true
	}
	return a.HasPendingWork(ctx)
}

// OnChange sets a function that is called when IsPresent may have changed. It returns at once and calls no use case.
func (a *Account) OnChange(listener func()) { a.stores.progress.OnChange(listener) }

// HasPendingWork reports whether a restored identity waits to be joined to a chain of its root by an identity:link plugin.
func (a *Account) HasPendingWork(ctx context.Context) bool {
	return a.stores.progress.pending.read(ctx) != nil
}
