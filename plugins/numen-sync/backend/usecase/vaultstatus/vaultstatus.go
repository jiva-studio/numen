// Package vaultstatus reports whether this device has an identity, whether the server is reachable and what stops the sync.
package vaultstatus

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/syncphase"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// Choice reports whether the person chose Numen Sync on this device, from what the device keeps.
type Choice interface {
	Execute(ctx context.Context) (bool, error)
}

// Contact tells how the last call of this device to the sync server ended.
type Contact interface {
	GetFailure() error
}

// Errors tells the first error that stops the sync of this device, with the params of its text, empty when there is none.
type Errors interface {
	GetError() (text string, params map[string]string)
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
}

// GetStatus reports the sync of this device from the identity, the choice and the last call to the server.
type GetStatus struct{ deps Deps }

// NewGetStatus returns the use case over the dependencies.
func NewGetStatus(deps Deps) *GetStatus { return &GetStatus{deps: deps} }

// Execute returns the status without calling the sync server. A device with no identity has no reachable server.
// A device that did not choose Numen Sync calls no server, so none is reachable. The server is reachable unless the last
// call to it failed with session.ErrUnreachable.
func (u *GetStatus) Execute(ctx context.Context) (syncphase.Device, error) {
	_, err := u.deps.Identity.GetPublicIdentity(ctx)
	if errors.Is(err, session.ErrNoIdentity) {
		return syncphase.Device{HasIdentity: false, IsChosen: false, IsReachable: false, StopReason: "", StopReasonParams: nil, SubscriptionChanges: 0, CatalogChanges: 0}, nil
	}
	if err != nil {
		return syncphase.Device{}, err
	}
	isChosen, err := u.isChosen(ctx)
	if err != nil {
		return syncphase.Device{}, err
	}
	reachable := isChosen && (u.deps.Contact == nil || !errors.Is(u.deps.Contact.GetFailure(), session.ErrUnreachable))
	var text string
	var params map[string]string
	if isChosen && u.deps.Errors != nil {
		text, params = u.deps.Errors.GetError()
	}
	status := syncphase.Device{
		HasIdentity: true, IsChosen: isChosen, IsReachable: reachable, StopReason: text, StopReasonParams: params,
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
