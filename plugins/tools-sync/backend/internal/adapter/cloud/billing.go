package cloud

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	domain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/subscription"
)

type subscriptionClient interface {
	GetSubscription(ctx context.Context) (accountprotocol.Subscription, error)
}

// SubscriptionAccess reads the subscription of the account.
type SubscriptionAccess struct{ client subscriptionClient }

// NewSubscriptionAccess returns the typed subscription client.
func NewSubscriptionAccess(client subscriptionClient) *SubscriptionAccess {
	return &SubscriptionAccess{client: client}
}

func (b *SubscriptionAccess) GetSubscription(ctx context.Context) (domain.State, error) {
	read, err := b.client.GetSubscription(ctx)
	if err != nil {
		return domain.State{}, err
	}
	return getState(read)
}

func getState(read accountprotocol.Subscription) (domain.State, error) {
	phase, err := getPhase(read.Phase)
	if err != nil {
		return domain.State{}, err
	}
	return domain.State{
		Role: getRole(read.Role), Actions: getActions(read.Actions), Phase: phase, PeriodEnd: read.PeriodEnd, WritesEnd: read.WritesEnd, DeleteAt: read.DeleteAt,
		PlanID: read.PlanID, QuotaBytes: read.QuotaBytes, UsedBytes: read.UsedBytes, IsCanceled: read.IsCanceled,
	}, nil
}

func getRole(wire accountv1.SubscriptionRole) domain.Role {
	switch wire {
	case accountv1.SubscriptionRole_SUBSCRIPTION_ROLE_OWNER:
		return domain.RoleOwner
	case accountv1.SubscriptionRole_SUBSCRIPTION_ROLE_MEMBER:
		return domain.RoleMember
	case accountv1.SubscriptionRole_SUBSCRIPTION_ROLE_UNSPECIFIED:
	}
	return domain.RoleNone
}

func getActions(wire []accountv1.SubscriptionAction) []domain.Action {
	var actions []domain.Action
	for _, one := range wire {
		switch one {
		case accountv1.SubscriptionAction_SUBSCRIPTION_ACTION_CHANGE_PLAN:
			actions = append(actions, domain.ActionChangePlan)
		case accountv1.SubscriptionAction_SUBSCRIPTION_ACTION_OPEN_BILLING_PORTAL:
			actions = append(actions, domain.ActionOpenBillingPortal)
		case accountv1.SubscriptionAction_SUBSCRIPTION_ACTION_UNLINK:
			actions = append(actions, domain.ActionUnlink)
		case accountv1.SubscriptionAction_SUBSCRIPTION_ACTION_RESUME:
			actions = append(actions, domain.ActionResume)
		case accountv1.SubscriptionAction_SUBSCRIPTION_ACTION_UNSPECIFIED:
		}
	}
	return actions
}

func getPhase(wire accountprotocol.SubscriptionPhase) (domain.Phase, error) {
	switch wire {
	case accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_NONE:
		return domain.PhaseNone, nil
	case accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE:
		return domain.PhaseActive, nil
	case accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_GRACE:
		return domain.PhaseGrace, nil
	case accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_READ_ONLY:
		return domain.PhaseReadOnly, nil
	case accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_DELETED:
		return domain.PhaseDeleted, nil
	case accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_UNSPECIFIED:
	}
	return 0, fmt.Errorf("the sync server sent the subscription phase %v that this version does not know", wire)
}
