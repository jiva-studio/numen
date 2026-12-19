// Package subscriptionwire answers the method of the views of Numen Sync about the subscription of the account, which gates the
// changes Sync sends. Numen Account sells and manages the subscription.
package subscriptionwire

import (
	"context"
	"errors"
	"time"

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
	return api.GetSubscriptionResponse{
		HasIdentity: false, IsSyncChosen: false, Phase: "", PeriodEndAt: "", WritesEndAt: "", DeleteAt: "", Plan: "",
		QuotaBytes: 0, UsedBytes: 0, IsCanceled: false, Role: "", Actions: nil,
	}
}

func getSubscriptionResponse(state subscription.State) api.GetSubscriptionResponse {
	return api.GetSubscriptionResponse{
		HasIdentity: true, IsSyncChosen: true, Phase: getPhase(state.Phase), PeriodEndAt: formatTime(state.PeriodEnd),
		WritesEndAt: formatTime(state.WritesEnd), DeleteAt: formatTime(state.DeleteAt),
		Plan: state.PlanID, QuotaBytes: state.QuotaBytes, UsedBytes: state.UsedBytes, IsCanceled: state.IsCanceled,
		Role: getRole(state.Role), Actions: getActions(state.Actions),
	}
}

func getRole(role subscription.Role) api.Role {
	switch role {
	case subscription.RoleOwner:
		return api.RoleOwner
	case subscription.RoleMember:
		return api.RoleMember
	case subscription.RoleNone:
	}
	return ""
}

func getActions(actions []subscription.Action) []api.Action {
	var wire []api.Action
	for _, action := range actions {
		switch action {
		case subscription.ActionChangePlan:
			wire = append(wire, api.ActionChangePlan)
		case subscription.ActionOpenBillingPortal:
			wire = append(wire, api.ActionOpenBillingPortal)
		case subscription.ActionUnlink:
			wire = append(wire, api.ActionUnlink)
		case subscription.ActionResume:
			wire = append(wire, api.ActionResume)
		}
	}
	return wire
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

func formatTime(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return at.UTC().Format(time.RFC3339)
}
