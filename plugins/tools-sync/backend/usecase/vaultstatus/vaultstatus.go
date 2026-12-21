// Package vaultstatus reports whether this device has an identity, whether the server is reachable and how many conflicts
// the vaults hold.
package vaultstatus

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Choice reports whether the person chose Numen Sync on this device, from what the device keeps.
type Choice interface {
	Execute(ctx context.Context) (bool, error)
}

// Contact tells how the last call of this device to the sync server ended.
type Contact interface {
	GetFailure() error
}

// Errors tells the first error that stops the sync of this device, empty when there is none.
type Errors interface {
	GetError() string
}

// SubscriptionChanges counts the hinted subscription, usage and catalog changes.
type SubscriptionChanges interface {
	CountSubscriptionChanges() uint64
	CountCatalogChanges() uint64
}

// Deps are what the status reads. None of them calls the sync server. Choice, Contact, Errors and Subscription are
// optional: without Choice the device counts as having chosen Numen Sync, without Contact the server counts as reachable,
// without Errors nothing stops the sync, and without Subscription the subscription never changes.
type Deps struct {
	Identity     ports.Identity
	Choice       Choice
	Contact      Contact
	Errors       Errors
	Subscription SubscriptionChanges
	Host         ports.Host
	Statuses     ports.Statuses
}

// Status is the state of the sync of this device. ConflictCount is zero when HasIdentity is false. IsChosen is whether the
// person chose Numen Sync on this device; the server is not asked while it is false. Error is the text of what stops the
// sync of a device that chose it, empty while nothing does. IsKeyPending is whether a vault holds its changes until it has
// the key of the epoch of the chain. SubscriptionChanges and CatalogChanges are zero when HasIdentity is false.
type Status struct {
	HasIdentity         bool
	IsChosen            bool
	IsReachable         bool
	ConflictCount       int
	IsKeyPending        bool
	Error               string
	SubscriptionChanges uint64
	CatalogChanges      uint64
}

// GetStatus reports the sync of this device from the identity, the choice, the last call to the server and the status
// of each vault.
type GetStatus struct{ deps Deps }

// NewGetStatus returns the use case over the dependencies.
func NewGetStatus(deps Deps) *GetStatus { return &GetStatus{deps: deps} }

// Execute returns the status without calling the sync server. A device with no identity has neither a reachable server
// nor conflicts to count. A device that did not choose Numen Sync calls no server, so none is reachable. The server is
// reachable unless the last call to it failed with session.ErrUnreachable.
func (u *GetStatus) Execute(ctx context.Context) (Status, error) {
	_, err := u.deps.Identity.GetPublicIdentity(ctx)
	if errors.Is(err, session.ErrNoIdentity) {
		return Status{HasIdentity: false, IsChosen: false, IsReachable: false, ConflictCount: 0, IsKeyPending: false, Error: "", SubscriptionChanges: 0, CatalogChanges: 0}, nil
	}
	if err != nil {
		return Status{}, err
	}
	isChosen, err := u.isChosen(ctx)
	if err != nil {
		return Status{}, err
	}
	reachable := isChosen && (u.deps.Contact == nil || !errors.Is(u.deps.Contact.GetFailure(), session.ErrUnreachable))
	summary, err := u.readVaults(ctx)
	if err != nil {
		return Status{}, err
	}
	text := ""
	if isChosen && u.deps.Errors != nil {
		text = u.deps.Errors.GetError()
	}
	status := Status{
		HasIdentity: true, IsChosen: isChosen, IsReachable: reachable, ConflictCount: summary.conflicts, IsKeyPending: summary.isKeyPending, Error: text,
		SubscriptionChanges: 0, CatalogChanges: 0,
	}
	if u.deps.Subscription != nil {
		status.SubscriptionChanges, status.CatalogChanges = u.deps.Subscription.CountSubscriptionChanges(), u.deps.Subscription.CountCatalogChanges()
	}
	return status, nil
}

func (u *GetStatus) isChosen(ctx context.Context) (bool, error) {
	if u.deps.Choice == nil {
		return true, nil
	}
	return u.deps.Choice.Execute(ctx)
}

// vaultSummary is what the statuses of the vaults add up to.
type vaultSummary struct {
	conflicts    int
	isKeyPending bool
}

func (u *GetStatus) readVaults(ctx context.Context) (vaultSummary, error) {
	summary := vaultSummary{conflicts: 0, isKeyPending: false}
	vaults, err := u.deps.Host.GetVaults(ctx)
	if err != nil {
		return summary, err
	}
	for _, vault := range vaults {
		status, err := u.deps.Statuses.ReadStatus(ctx, vault.ID)
		if ctx.Err() != nil {
			return summary, ctx.Err()
		}
		if err != nil {
			continue
		}
		summary.conflicts += status.ConflictCount
		summary.isKeyPending = summary.isKeyPending || status.IsKeyPending
	}
	return summary, nil
}
