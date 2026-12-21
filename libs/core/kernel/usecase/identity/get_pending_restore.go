package identity

import (
	"context"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
)

// GetPendingRestore reads the public keys of the pending join of a restored identity.
type GetPendingRestore struct{ restores restoreHold }

// NewGetPendingRestore reads the pending join held in d, shared with the windows and plugins of the same installation.
func NewGetPendingRestore(d Deps) *GetPendingRestore {
	return &GetPendingRestore{restores: d.progress.restores}
}

// Execute returns the root key and the device key of the restored identity while its join is pending, or a value with IsPending
// false.
func (u *GetPendingRestore) Execute(ctx context.Context) (identitydomain.PendingRestore, error) {
	store, release := u.restores.hold(ctx)
	defer release()
	restore := store.current
	if restore == nil {
		return identitydomain.PendingRestore{}, nil
	}
	return identitydomain.PendingRestore{
		IsPending:     true,
		RootSignKey:   restore.recovery.Public().Sign,
		DeviceSignKey: restore.device.Public().Sign,
	}, nil
}
