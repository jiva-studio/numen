// Package vaultstatus reports whether this device has an identity, whether the server is reachable and how many conflicts
// the vaults hold.
package vaultstatus

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Deps are what the status reads.
type Deps struct {
	Identity ports.Identity
	Chain    ports.Chain
	Host     ports.Host
	Statuses ports.Statuses
}

// Status is the state of the sync of this device. ConflictCount is zero when HasIdentity is false. IsChosen is whether the
// person chose Numen Sync on this device; the server is not asked while it is false.
type Status struct {
	HasIdentity   bool
	IsChosen      bool
	IsReachable   bool
	ConflictCount int
}

// GetStatus reports the sync of this device from the identity, the account chain and the status of each vault.
type GetStatus struct{ deps Deps }

// NewGetStatus returns the use case over the dependencies.
func NewGetStatus(deps Deps) *GetStatus { return &GetStatus{deps: deps} }

// Execute returns the status. A device with no identity has neither a reachable server nor conflicts to count. The
// server is reachable unless asking it for the account chain fails with session.ErrUnreachable. A device that did not
// choose Numen Sync signs in to nothing, so the chain is not asked for.
func (u *GetStatus) Execute(ctx context.Context) (Status, error) {
	_, err := u.deps.Identity.GetPublicIdentity(ctx)
	if errors.Is(err, session.ErrNoIdentity) {
		return Status{HasIdentity: false, IsChosen: false, IsReachable: false, ConflictCount: 0}, nil
	}
	if err != nil {
		return Status{}, err
	}
	_, err = u.deps.Chain.GetAccountChain(ctx)
	isChosen := !errors.Is(err, session.ErrSyncNotChosen)
	reachable := isChosen && !errors.Is(err, session.ErrUnreachable)
	count, err := u.countConflicts(ctx)
	if err != nil {
		return Status{}, err
	}
	return Status{HasIdentity: true, IsChosen: isChosen, IsReachable: reachable, ConflictCount: count}, nil
}

func (u *GetStatus) countConflicts(ctx context.Context) (int, error) {
	vaults, err := u.deps.Host.GetVaults(ctx)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, vault := range vaults {
		status, err := u.deps.Statuses.ReadStatus(ctx, vault.ID)
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		if err != nil {
			continue
		}
		total += status.ConflictCount
	}
	return total, nil
}
