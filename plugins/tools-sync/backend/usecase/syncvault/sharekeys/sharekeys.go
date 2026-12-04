// Package sharekeys keeps the keys of the shares of a synced vault current before a pass sends: it wraps the key of
// a new share for its folder and rotates the key of a share one of whose readers revoked a device.
package sharekeys

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// SharesReader reads the shares of a vault.
type SharesReader interface {
	Execute(ctx context.Context, id domain.VaultID) ([]share.Root, error)
}

// Rewrapper rewraps the files of a share.
type Rewrapper interface {
	Execute(ctx context.Context, id domain.VaultID, root share.Root) error
}

// Rotator rotates the key of a share one of whose readers revoked a device, and reports whether it appended a rotation.
type Rotator interface {
	Execute(ctx context.Context, id domain.VaultID, root share.Root) (bool, error)
}

// Deps are what keeping the keys of the shares needs.
type Deps struct {
	Shares SharesReader
	Rewrap Rewrapper
	Rotate Rotator
	Health ports.Health
}

// ShareKeys keeps the keys of the shares of a vault current.
type ShareKeys struct {
	deps Deps
}

// NewShareKeys returns the use case over the dependencies.
func NewShareKeys(deps Deps) *ShareKeys {
	return &ShareKeys{deps: deps}
}

// Wrap rewraps the files of every open share of shares that was just created.
func (u *ShareKeys) Wrap(ctx context.Context, id domain.VaultID, shares []share.Root) error {
	for _, root := range shares {
		if root.IsClosed || root.Phase != share.PhaseCreated {
			continue
		}
		if err := u.deps.Rewrap.Execute(ctx, id, root); err != nil {
			return err
		}
	}
	return nil
}

// Rotate rotates the key of every share of shares that is due and returns the shares as they are then. It returns
// share.RotationPendingError naming the folders still due, and clears its warning when none is.
func (u *ShareKeys) Rotate(ctx context.Context, id domain.VaultID, shares []share.Root) ([]share.Root, error) {
	isDue := false
	for _, root := range shares {
		if !root.IsRotationDue() {
			continue
		}
		isDue = true
		if _, err := u.deps.Rotate.Execute(ctx, id, root); err != nil {
			return shares, err
		}
	}
	if isDue {
		read, err := u.deps.Shares.Execute(ctx, id)
		if err != nil {
			return shares, err
		}
		shares = read
	}
	var pending []string
	for _, root := range shares {
		if root.IsRotationDue() {
			pending = append(pending, root.Folder)
		}
	}
	if len(pending) == 0 {
		return shares, u.deps.Health.Clear(ctx, healthkey.Create(share.RotationPendingKey, string(id)))
	}
	// A share still due holds every write of the pass: a new revision would go under the key the revoked device holds.
	return shares, share.RotationPendingError{Folders: pending}
}

// Refresh reads the shares of the vault again, as after the server refused a revision sealed under an old key, and
// rotates the keys that are due.
func (u *ShareKeys) Refresh(ctx context.Context, id domain.VaultID) ([]share.Root, error) {
	shares, err := u.deps.Shares.Execute(ctx, id)
	if err != nil {
		return nil, err
	}
	return u.Rotate(ctx, id, shares)
}
