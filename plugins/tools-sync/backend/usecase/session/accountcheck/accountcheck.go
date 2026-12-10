// Package accountcheck drops what the sync holds for an account once the identity of this device is gone or belongs to
// another account.
package accountcheck

import (
	"context"
	"errors"
	"sync"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Holder keeps something of the account the session signed in to: its token, its stream of hints or its reads.
type Holder interface {
	DropAccount()
}

// Identity is the identity of this device. Each read of it that finds no identity, or the identity of another account
// than the read before, drops what the holders keep before it returns. The first read drops them only when it finds no
// identity.
type Identity struct {
	identity ports.Identity
	holders  []Holder

	mu      sync.Mutex
	isRead  bool
	account string
}

var _ ports.Identity = (*Identity)(nil)

// NewIdentity returns the identity read through identity, which drops what the holders keep.
func NewIdentity(identity ports.Identity, holders ...Holder) *Identity {
	return &Identity{identity: identity, holders: holders, mu: sync.Mutex{}, isRead: false, account: ""}
}

// GetPublicIdentity returns what is public of the identity, or session.ErrNoIdentity.
func (i *Identity) GetPublicIdentity(ctx context.Context) (session.Identity, error) {
	public, err := i.identity.GetPublicIdentity(ctx)
	switch {
	case errors.Is(err, session.ErrNoIdentity):
		i.setAccount("")
	case err == nil:
		i.setAccount(public.AccountFingerprint)
	}
	return public, err
}

// SignAsDevice signs with the key of the device of the host and checks no account: only a read of the identity drops.
func (i *Identity) SignAsDevice(ctx context.Context, message []byte) ([]byte, error) {
	return i.identity.SignAsDevice(ctx, message)
}

func (i *Identity) setAccount(account string) {
	if !i.swapAccount(account) {
		return
	}
	for _, holder := range i.holders {
		holder.DropAccount()
	}
}

func (i *Identity) swapAccount(account string) bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	isFirst, previous := !i.isRead, i.account
	i.isRead, i.account = true, account
	if isFirst {
		return account == ""
	}
	return previous != "" && previous != account
}
