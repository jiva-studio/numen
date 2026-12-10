package cloud

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	domain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/subscription"
)

type subscriptionClient interface {
	GetSubscription(ctx context.Context) (syncprotocol.Subscription, error)
	ListPlans(ctx context.Context) ([]syncprotocol.Plan, error)
	ChangePlan(ctx context.Context, plan, requestID string) (syncprotocol.Subscription, error)
	LinkSubscription(ctx context.Context, licenseKey string) (syncprotocol.Subscription, error)
	UnlinkSubscription(ctx context.Context, requestID string) (syncprotocol.Subscription, error)
}

type renewalClient interface {
	ResumeSubscription(ctx context.Context, requestID string) (syncprotocol.Subscription, error)
}

// SubscriptionAccess reads the account's subscription and asks for a payment page or a plan change.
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

// ListPlans reads a plan with no period as a monthly plan: a sync server without jiva-studio/numen-cloud#161 sells
// monthly plans only and sends no period.
func (b *SubscriptionAccess) ListPlans(ctx context.Context) ([]domain.Plan, error) {
	read, err := b.client.ListPlans(ctx)
	if err != nil {
		return nil, err
	}
	plans := make([]domain.Plan, 0, len(read))
	for _, plan := range read {
		period, err := getPeriod(plan.Period)
		if err != nil {
			return nil, err
		}
		plans = append(plans, domain.Plan{ID: plan.ID, Name: plan.Name, QuotaBytes: plan.QuotaBytes, PriceCents: plan.PriceCents, Currency: plan.Currency, Period: period, IsChargedNow: plan.IsChargedNow})
	}
	return plans, nil
}

func getPeriod(wire syncprotocol.BillingPeriod) (domain.Period, error) {
	switch wire {
	case syncv1.BillingPeriod_BILLING_PERIOD_UNSPECIFIED, syncv1.BillingPeriod_BILLING_PERIOD_MONTH:
		return domain.PeriodMonth, nil
	case syncv1.BillingPeriod_BILLING_PERIOD_YEAR:
		return domain.PeriodYear, nil
	}
	return 0, fmt.Errorf("the sync server sent the billing period %v that this version does not know", wire)
}

func (b *SubscriptionAccess) ChangePlan(ctx context.Context, plan, requestID string) (domain.State, error) {
	read, err := b.client.ChangePlan(ctx, plan, requestID)
	if err != nil {
		return domain.State{}, err
	}
	return getState(read)
}

func getState(read syncprotocol.Subscription) (domain.State, error) {
	phase, err := getPhase(read.Phase)
	if err != nil {
		return domain.State{}, err
	}
	return domain.State{
		Role: getRole(read.Role), Actions: getActions(read.Actions), Phase: phase, PeriodEnd: read.PeriodEnd, WritesEnd: read.WritesEnd, DeleteAt: read.DeleteAt,
		PlanID: read.PlanID, QuotaBytes: read.QuotaBytes, UsedBytes: read.UsedBytes, IsTrial: read.IsTrial, IsCanceled: read.IsCanceled,
	}, nil
}

func getRole(wire syncv1.SubscriptionRole) domain.Role {
	switch wire {
	case syncv1.SubscriptionRole_SUBSCRIPTION_ROLE_OWNER:
		return domain.RoleOwner
	case syncv1.SubscriptionRole_SUBSCRIPTION_ROLE_MEMBER:
		return domain.RoleMember
	case syncv1.SubscriptionRole_SUBSCRIPTION_ROLE_UNSPECIFIED:
	}
	return domain.RoleNone
}

func getActions(wire []syncv1.SubscriptionAction) []domain.Action {
	var actions []domain.Action
	for _, one := range wire {
		switch one {
		case syncv1.SubscriptionAction_SUBSCRIPTION_ACTION_CHANGE_PLAN:
			actions = append(actions, domain.ActionChangePlan)
		case syncv1.SubscriptionAction_SUBSCRIPTION_ACTION_OPEN_BILLING_PORTAL:
			actions = append(actions, domain.ActionOpenBillingPortal)
		case syncv1.SubscriptionAction_SUBSCRIPTION_ACTION_UNLINK:
			actions = append(actions, domain.ActionUnlink)
		case syncv1.SubscriptionAction_SUBSCRIPTION_ACTION_RESUME:
			actions = append(actions, domain.ActionResume)
		case syncv1.SubscriptionAction_SUBSCRIPTION_ACTION_UNSPECIFIED:
		}
	}
	return actions
}

func getPhase(wire syncprotocol.SubscriptionPhase) (domain.Phase, error) {
	switch wire {
	case syncv1.SubscriptionPhase_SUBSCRIPTION_PHASE_NONE:
		return domain.PhaseNone, nil
	case syncv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE:
		return domain.PhaseActive, nil
	case syncv1.SubscriptionPhase_SUBSCRIPTION_PHASE_GRACE:
		return domain.PhaseGrace, nil
	case syncv1.SubscriptionPhase_SUBSCRIPTION_PHASE_READ_ONLY:
		return domain.PhaseReadOnly, nil
	case syncv1.SubscriptionPhase_SUBSCRIPTION_PHASE_DELETED:
		return domain.PhaseDeleted, nil
	case syncv1.SubscriptionPhase_SUBSCRIPTION_PHASE_UNSPECIFIED:
	}
	return 0, fmt.Errorf("the sync server sent the subscription phase %v that this version does not know", wire)
}

func (b *SubscriptionAccess) LinkSubscription(ctx context.Context, licenseKey string) (domain.State, error) {
	read, err := b.client.LinkSubscription(ctx, licenseKey)
	if limited, isLimited := errors.AsType[syncprotocol.RateLimitedError](err); isLimited {
		return domain.State{}, domain.KeyRateLimitedError{RetryAfter: limited.RetryAfter, Cause: err}
	}
	if err != nil {
		return domain.State{}, err
	}
	return getState(read)
}

func (b *SubscriptionAccess) UnlinkSubscription(ctx context.Context, requestID string) (domain.State, error) {
	read, err := b.client.UnlinkSubscription(ctx, requestID)
	if err != nil {
		return domain.State{}, err
	}
	return getState(read)
}

// Renewals takes back the cancellation of the account's subscription.
type Renewals struct{ client renewalClient }

// NewRenewals returns the typed client of the renewals.
func NewRenewals(client renewalClient) *Renewals { return &Renewals{client: client} }

// ResumeSubscription takes back the cancellation and returns the subscription of the account.
func (r *Renewals) ResumeSubscription(ctx context.Context, requestID string) (domain.State, error) {
	read, err := r.client.ResumeSubscription(ctx, requestID)
	if err != nil {
		return domain.State{}, err
	}
	return getState(read)
}
