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
	CreateCheckout(ctx context.Context, plan string) (string, error)
	ChangePlan(ctx context.Context, plan string) (syncprotocol.Subscription, error)
	LinkSubscription(ctx context.Context, licenseKey string) (syncprotocol.Subscription, error)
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

func (b *SubscriptionAccess) ListPlans(ctx context.Context) ([]domain.Plan, error) {
	read, err := b.client.ListPlans(ctx)
	if err != nil {
		return nil, err
	}
	plans := make([]domain.Plan, 0, len(read))
	for _, plan := range read {
		plans = append(plans, domain.Plan{ID: plan.ID, Name: plan.Name, QuotaBytes: plan.QuotaBytes, PriceCents: plan.PriceCents, Currency: plan.Currency})
	}
	return plans, nil
}

func (b *SubscriptionAccess) CreateCheckout(ctx context.Context, plan string) (string, error) {
	address, err := b.client.CreateCheckout(ctx, plan)
	return address, err
}

func (b *SubscriptionAccess) ChangePlan(ctx context.Context, plan string) (domain.State, error) {
	read, err := b.client.ChangePlan(ctx, plan)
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
		Phase: phase, PeriodEnd: read.PeriodEnd, WritesEnd: read.WritesEnd, DeleteAt: read.DeleteAt,
		PlanID: read.PlanID, QuotaBytes: read.QuotaBytes, UsedBytes: read.UsedBytes, IsTrial: read.IsTrial, LinkedByKey: read.LinkedByKey,
	}, nil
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
