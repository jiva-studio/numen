package devicelink

import (
	"context"
)

// PutChainStale takes the length of a longer chain the server holds.
type PutChainStale struct {
	links  linkHold
	record IdentityRecord
}

// NewPutChainStale returns the use case that takes the length of a longer chain of the server.
func NewPutChainStale(d Deps) *PutChainStale {
	return &PutChainStale{links: d.links, record: d.record}
}

// Execute keeps the length when it is above the length of the chain of this device, until a plugin adopts a chain. A length
// at or below it changes nothing.
func (u *PutChainStale) Execute(ctx context.Context, length uint32) error {
	state, err := u.record.ReadState(ctx)
	if err != nil {
		return err
	}
	if int(length) <= state.Chain.Len() {
		return nil
	}
	store, release := u.links.hold()
	defer release()
	if length > store.staleLength {
		store.staleLength = length
		store.bumpLocked()
	}
	return nil
}
