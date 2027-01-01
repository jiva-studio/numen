package server

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	domain "github.com/jiva-studio/numen/plugins/numen-account/backend/domain/subscription"
)

type subscriptionClient interface {
	GetSubscription(ctx context.Context) (accountprotocol.Subscription, error)
	ListPlans(ctx context.Context, isPublic bool) ([]accountprotocol.Plan, error)
	ChangePlan(ctx context.Context, plan, requestID string) (accountprotocol.Subscription, error)
	LinkSubscription(ctx context.Context, licenseKey string) (accountprotocol.Subscription, error)
	UnlinkSubscription(ctx context.Context, requestID string) (accountprotocol.Subscription, error)
}

type renewalClient interface {
	ResumeSubscription(ctx context.Context, requestID string) (accountprotocol.Subscription, error)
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

// ListPlans reads a plan with no period as a monthly plan and drops the products of a store this version does not know.
func (b *SubscriptionAccess) ListPlans(ctx context.Context, isPublic bool) ([]domain.Plan, error) {
	read, err := b.client.ListPlans(ctx, isPublic)
	if err != nil {
		return nil, err
	}
	plans := make([]domain.Plan, 0, len(read))
	for _, plan := range read {
		period, err := getPeriod(plan.Period)
		if err != nil {
			return nil, err
		}
		plans = append(plans, domain.Plan{
			ID: plan.ID, Name: plan.Name, QuotaBytes: plan.QuotaBytes, PriceCents: plan.PriceCents, Currency: plan.Currency,
			Period: period, IsChargedNow: plan.IsChargedNow, IsRecommended: plan.IsRecommended,
			UsageMultiple: plan.UsageMultiple, StoreProducts: getStoreProducts(plan.StoreProducts),
		})
	}
	return plans, nil
}

func getPeriod(wire accountprotocol.BillingPeriod) (domain.Period, error) {
	switch wire {
	case accountv1.BillingPeriod_BILLING_PERIOD_UNSPECIFIED, accountv1.BillingPeriod_BILLING_PERIOD_MONTH:
		return domain.PeriodMonth, nil
	case accountv1.BillingPeriod_BILLING_PERIOD_YEAR:
		return domain.PeriodYear, nil
	}
	// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="ListPlans returns on the error and never reads the period"
	return 0, fmt.Errorf("the account server sent the billing period %v that this version does not know", wire)
}

func (b *SubscriptionAccess) ChangePlan(ctx context.Context, plan, requestID string) (domain.State, error) {
	read, err := b.client.ChangePlan(ctx, plan, requestID)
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
		Store: getStore(read.Store), IsPaymentFailed: read.IsPaymentFailed,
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
	// gomutants:disable-next-line RETURN_ZERO reason="RoleNone is the zero value of domain.Role"
	return domain.RoleNone
}

func getStore(wire accountv1.SubscriptionStore) domain.Store {
	switch wire {
	case accountv1.SubscriptionStore_SUBSCRIPTION_STORE_UNSPECIFIED:
		// gomutants:disable-next-line RETURN_ZERO reason="StoreNone is the zero value of domain.Store"
		return domain.StoreNone
	case accountv1.SubscriptionStore_SUBSCRIPTION_STORE_WEBSITE:
		return domain.StoreWebsite
	case accountv1.SubscriptionStore_SUBSCRIPTION_STORE_GOOGLE_PLAY:
		return domain.StoreGooglePlay
	case accountv1.SubscriptionStore_SUBSCRIPTION_STORE_APP_STORE:
		return domain.StoreAppStore
	}
	return domain.StoreOther
}

func getStoreProducts(wire []accountprotocol.StoreProduct) []domain.StoreProduct {
	var products []domain.StoreProduct
	for _, product := range wire {
		store := getStore(product.Store)
		if store == domain.StoreNone || store == domain.StoreOther {
			continue
		}
		products = append(products, domain.StoreProduct{Store: store, ProductID: product.ProductID, BasePlanID: product.BasePlanID})
	}
	return products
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
	// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="getState returns on the error and never reads the phase"
	return 0, fmt.Errorf("the account server sent the subscription phase %v that this version does not know", wire)
}

func (b *SubscriptionAccess) LinkSubscription(ctx context.Context, licenseKey string) (domain.State, error) {
	read, err := b.client.LinkSubscription(ctx, licenseKey)
	if limited, isLimited := errors.AsType[session.RateLimitedError](err); isLimited {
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
