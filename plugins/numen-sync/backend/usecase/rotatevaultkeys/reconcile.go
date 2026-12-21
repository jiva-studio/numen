package rotatevaultkeys

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
)

// ReconcileVaultKeys leaves a vault one key of each epoch: the one the catalog of the server holds. A key of this
// device of an epoch the catalog lacks, which a restored server lost, is appended to the catalog again, and a key of
// an epoch the catalog holds under another key is replaced by the key of the catalog.
type ReconcileVaultKeys struct{ keys *RotateVaultKeys }

// NewReconcileVaultKeys returns the use case over the dependencies.
func NewReconcileVaultKeys(deps Deps) *ReconcileVaultKeys {
	return &ReconcileVaultKeys{keys: NewRotateVaultKeys(deps)}
}

// Execute reports whether a key of the vault on this device changed. A vault that is not connected, a received share,
// a vault the catalog does not list or lists as removed, and a vault of a revoked device are left alone.
func (u *ReconcileVaultKeys) Execute(ctx context.Context, id domain.VaultID) (bool, error) {
	target, err := u.keys.readTarget(ctx, id)
	if errors.Is(err, vaultlink.ErrNotConnected) {
		return false, nil
	}
	if err != nil || target.link.Kind == vaultlink.KindReceived {
		return false, err
	}
	own, err := u.keys.deps.Identity.GetPublicIdentity(ctx)
	if err != nil || own.IsRevoked {
		return false, err
	}
	local, err := vaultlink.OpenKeys(ctx, u.keys.deps.Crypto, target.link)
	if err != nil {
		return false, err
	}
	for range maxTries {
		keys, isDone, err := u.tryReconcile(ctx, target, local, own)
		if err != nil {
			return false, err
		}
		if !isDone {
			continue
		}
		if keys == nil || vaultlink.IsSameKeys(keys, local) {
			return false, nil
		}
		return true, u.replace(ctx, target, keys)
	}
	return false, ErrCatalogBusy
}

func (u *ReconcileVaultKeys) tryReconcile(ctx context.Context, target connectedVault, local []vaultlink.VaultKey, own session.Identity) ([]vaultlink.VaultKey, bool, error) {
	entries, err := u.keys.readEntries(ctx, own)
	if err != nil {
		return nil, true, err
	}
	last := getLastEntry(entries, target.remote)
	if last == nil {
		return nil, true, nil
	}
	body, err := u.keys.openBody(ctx, last)
	if err != nil || body.Removed {
		return nil, true, err
	}
	merged, isMissing := vaultlink.MergeKeys(body.GetKeys(), local)
	if !isMissing {
		return merged, true, nil
	}
	keys, err := u.keys.append(ctx, entries, last.VaultID, withKeys(body, merged), own)
	return keys, keys != nil || err != nil, err
}

func (u *ReconcileVaultKeys) replace(ctx context.Context, target connectedVault, keys []vaultlink.VaultKey) error {
	first, later, err := vaultlink.SealKeys(ctx, u.keys.deps.Crypto, target.remote, keys)
	if err != nil {
		return err
	}
	return u.keys.deps.State.UpdateLink(ctx, target.id, func(fresh *vaultlink.Link) error {
		fresh.SealedKey, fresh.LaterKeys = first, later
		return nil
	})
}
