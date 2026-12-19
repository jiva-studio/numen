// Package subscriptionwire answers the method of the views of Numen Sync about the subscription of the account, which gates the
// changes Sync sends. Numen Account sells and manages the subscription.
package subscriptionwire

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	sessiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	usecase "github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/subscription"
)

// Subscription answers the method of the views about the subscription of the account.
type Subscription struct {
	identity ports.Identity
	read     *usecase.ReadSubscription
}

// New returns the method over the identity of the device and the use case it runs.
func New(identity ports.Identity, read *usecase.ReadSubscription) *Subscription {
	return &Subscription{identity: identity, read: read}
}

// GetSubscription returns the subscription of the account. A device with no identity, or on which the person did not
// choose Numen Sync, gets an empty answer and the server is not asked.
func (s *Subscription) GetSubscription(ctx context.Context, _ api.GetSubscriptionRequest) (api.GetSubscriptionResponse, error) {
	none := getNoSubscriptionResponse()
	_, err := s.identity.GetPublicIdentity(ctx)
	if errors.Is(err, sessiondomain.ErrNoIdentity) {
		return none, nil
	}
	if err != nil {
		return none, err
	}
	state, err := s.read.Execute(ctx)
	if errors.Is(err, sessiondomain.ErrSyncNotChosen) {
		none.HasIdentity = true
		return none, nil
	}
	if err != nil {
		return none, err
	}
	return getSubscriptionResponse(state), nil
}

func getNoSubscriptionResponse() api.GetSubscriptionResponse {
	return api.GetSubscriptionResponse{HasIdentity: false, IsSyncChosen: false, Phase: ""}
}

func getSubscriptionResponse(state subscription.State) api.GetSubscriptionResponse {
	return api.GetSubscriptionResponse{HasIdentity: true, IsSyncChosen: true, Phase: getPhase(state.Phase)}
}

func getPhase(phase subscription.Phase) api.Phase {
	switch phase {
	case subscription.PhaseActive:
		return api.PhaseActive
	case subscription.PhaseGrace:
		return api.PhaseGrace
	case subscription.PhaseReadOnly:
		return api.PhaseReadOnly
	case subscription.PhaseDeleted:
		return api.PhaseDeleted
	case subscription.PhaseNone:
	}
	return api.PhaseNone
}
