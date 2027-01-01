package server_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	domain "github.com/jiva-studio/numen/plugins/numen-account/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/internal/adapter/server"
)

type billingClient struct {
	state accountprotocol.Subscription
	plans []accountprotocol.Plan
	err   error
}

func (c billingClient) GetSubscription(context.Context) (accountprotocol.Subscription, error) {
	return c.state, c.err
}

func (c billingClient) ListPlans(context.Context, bool) ([]accountprotocol.Plan, error) {
	return c.plans, c.err
}

func (c billingClient) ChangePlan(context.Context, string, string) (accountprotocol.Subscription, error) {
	return c.state, c.err
}

func (c billingClient) LinkSubscription(context.Context, string) (accountprotocol.Subscription, error) {
	return c.state, c.err
}

func (c billingClient) UnlinkSubscription(context.Context, string) (accountprotocol.Subscription, error) {
	return c.state, c.err
}

func (c billingClient) ResumeSubscription(context.Context, string) (accountprotocol.Subscription, error) {
	return c.state, c.err
}

type stateAnswer struct {
	state domain.State
	err   error
}

func callEveryStateMethod(t *testing.T, client billingClient) map[string]stateAnswer {
	t.Helper()
	access, answers := server.NewSubscriptionAccess(client), map[string]stateAnswer{}
	record := func(method string, state domain.State, err error) {
		answers[method] = stateAnswer{state: state, err: err}
	}
	state, err := access.GetSubscription(t.Context())
	record("GetSubscription", state, err)
	state, err = access.ChangePlan(t.Context(), "plus", "change-to-plus")
	record("ChangePlan", state, err)
	state, err = access.LinkSubscription(t.Context(), "key")
	record("LinkSubscription", state, err)
	state, err = access.UnlinkSubscription(t.Context(), "leave-the-family")
	record("UnlinkSubscription", state, err)
	state, err = server.NewRenewals(client).ResumeSubscription(t.Context(), "renew-again")
	record("ResumeSubscription", state, err)
	return answers
}

func TestSubscriptionAccess_ReturnsTheSubscriptionTheServerSent(t *testing.T) {
	t.Parallel()
	periodEnd := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	writesEnd, deleteAt := periodEnd.Add(7*24*time.Hour), periodEnd.Add(60*24*time.Hour)
	sent := accountprotocol.Subscription{
		Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_READ_ONLY, PeriodEnd: periodEnd, WritesEnd: writesEnd, DeleteAt: deleteAt,
		PlanID: "basic", QuotaBytes: 10 << 30, UsedBytes: 20 << 30, IsCanceled: true, IsPaymentFailed: true,
	}
	want := domain.State{
		Phase: domain.PhaseReadOnly, PeriodEnd: periodEnd, WritesEnd: writesEnd, DeleteAt: deleteAt,
		PlanID: "basic", QuotaBytes: 10 << 30, UsedBytes: 20 << 30, IsCanceled: true, IsPaymentFailed: true,
	}

	for method, got := range callEveryStateMethod(t, billingClient{state: sent}) {
		if got.err != nil || !reflect.DeepEqual(got.state, want) {
			t.Errorf("%s = (%+v, %v), want %+v", method, got.state, got.err, want)
		}
	}
}

func TestSubscriptionAccess_ReturnsTheErrorOfTheServerAndNoSubscription(t *testing.T) {
	t.Parallel()
	client := billingClient{
		state: accountprotocol.Subscription{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, PlanID: "plus"},
		plans: []accountprotocol.Plan{{ID: "plus"}}, err: session.ErrUnreachable,
	}

	for method, got := range callEveryStateMethod(t, client) {
		if !errors.Is(got.err, session.ErrUnreachable) || got.state.PlanID != "" {
			t.Errorf("%s = (%+v, %v), want ErrUnreachable and no subscription", method, got.state, got.err)
		}
	}
	if plans, err := server.NewSubscriptionAccess(client).ListPlans(t.Context(), false); !errors.Is(err, session.ErrUnreachable) || len(plans) != 0 {
		t.Errorf("ListPlans = (%+v, %v), want ErrUnreachable and no plans", plans, err)
	}
}

func TestSubscriptionAccess_ReturnsTheWaitOfTheLimitOfLicenseKeys(t *testing.T) {
	t.Parallel()
	client := billingClient{err: session.RateLimitedError{RetryAfter: 90 * time.Second}}

	_, err := server.NewSubscriptionAccess(client).LinkSubscription(t.Context(), "key")

	if limited, isLimited := errors.AsType[domain.KeyRateLimitedError](err); !isLimited || limited.RetryAfter != 90*time.Second {
		t.Errorf("error = %v, want KeyRateLimitedError after 90 seconds", err)
	}
}

func TestSubscriptionAccess_ReadsThePhase(t *testing.T) {
	t.Parallel()
	for wire, want := range map[accountv1.SubscriptionPhase]domain.Phase{
		accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_NONE:      domain.PhaseNone,
		accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE:    domain.PhaseActive,
		accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_GRACE:     domain.PhaseGrace,
		accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_READ_ONLY: domain.PhaseReadOnly,
		accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_DELETED:   domain.PhaseDeleted,
	} {
		client := billingClient{state: accountprotocol.Subscription{Phase: wire}}

		got, err := server.NewSubscriptionAccess(client).GetSubscription(t.Context())

		if err != nil || !reflect.DeepEqual(got, domain.State{Phase: want}) {
			t.Errorf("GetSubscription of %v = (%+v, %v), want only the phase %v", wire, got, err, want)
		}
	}
}

func TestSubscriptionAccess_RefusesAPhaseItDoesNotKnow(t *testing.T) {
	t.Parallel()
	client := billingClient{state: accountprotocol.Subscription{Phase: accountv1.SubscriptionPhase(42)}}

	if _, err := server.NewSubscriptionAccess(client).GetSubscription(t.Context()); err == nil {
		t.Error("GetSubscription with an unknown phase succeeded, want an error")
	}
}

func TestSubscriptionAccess_ReadsTheRoleAndTheActionsItKnows(t *testing.T) {
	t.Parallel()
	for name, one := range map[string]struct {
		role        accountv1.SubscriptionRole
		actions     []accountv1.SubscriptionAction
		wantRole    domain.Role
		wantActions []domain.Action
	}{
		"owner": {
			role: accountv1.SubscriptionRole_SUBSCRIPTION_ROLE_OWNER,
			actions: []accountv1.SubscriptionAction{
				accountv1.SubscriptionAction_SUBSCRIPTION_ACTION_CHANGE_PLAN,
				accountv1.SubscriptionAction_SUBSCRIPTION_ACTION_OPEN_BILLING_PORTAL,
				accountv1.SubscriptionAction_SUBSCRIPTION_ACTION_RESUME,
			},
			wantRole:    domain.RoleOwner,
			wantActions: []domain.Action{domain.ActionChangePlan, domain.ActionOpenBillingPortal, domain.ActionResume},
		},
		"member": {
			role:        accountv1.SubscriptionRole_SUBSCRIPTION_ROLE_MEMBER,
			actions:     []accountv1.SubscriptionAction{accountv1.SubscriptionAction_SUBSCRIPTION_ACTION_UNLINK},
			wantRole:    domain.RoleMember,
			wantActions: []domain.Action{domain.ActionUnlink},
		},
		"unknown role": {role: accountv1.SubscriptionRole(99), actions: nil, wantRole: domain.RoleNone, wantActions: nil},
		"unknown and unspecified actions": {
			role: accountv1.SubscriptionRole_SUBSCRIPTION_ROLE_OWNER,
			actions: []accountv1.SubscriptionAction{
				accountv1.SubscriptionAction(99),
				accountv1.SubscriptionAction_SUBSCRIPTION_ACTION_UNSPECIFIED,
				accountv1.SubscriptionAction_SUBSCRIPTION_ACTION_CHANGE_PLAN,
			},
			wantRole:    domain.RoleOwner,
			wantActions: []domain.Action{domain.ActionChangePlan},
		},
	} {
		client := billingClient{state: accountprotocol.Subscription{
			Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, Role: one.role, Actions: one.actions,
		}}

		got, err := server.NewSubscriptionAccess(client).GetSubscription(t.Context())

		if err != nil || got.Role != one.wantRole || !slices.Equal(got.Actions, one.wantActions) {
			t.Errorf("%s: role %v, actions %v, error %v, want %v and %v", name, got.Role, got.Actions, err, one.wantRole, one.wantActions)
		}
	}
}

func TestSubscriptionAccess_ReadsTheStoreAndAnUnknownOneAsOther(t *testing.T) {
	t.Parallel()
	for wire, want := range map[accountv1.SubscriptionStore]domain.Store{
		accountv1.SubscriptionStore_SUBSCRIPTION_STORE_UNSPECIFIED: domain.StoreNone,
		accountv1.SubscriptionStore_SUBSCRIPTION_STORE_WEBSITE:     domain.StoreWebsite,
		accountv1.SubscriptionStore_SUBSCRIPTION_STORE_GOOGLE_PLAY: domain.StoreGooglePlay,
		accountv1.SubscriptionStore_SUBSCRIPTION_STORE_APP_STORE:   domain.StoreAppStore,
		accountv1.SubscriptionStore(99):                            domain.StoreOther,
	} {
		client := billingClient{state: accountprotocol.Subscription{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, Store: wire}}

		got, err := server.NewSubscriptionAccess(client).GetSubscription(t.Context())

		if err != nil || got.Store != want {
			t.Errorf("store of %v = %v, error %v, want %v", wire, got.Store, err, want)
		}
	}
}

func TestSubscriptionAccess_ListsThePlansInTheOrderOfTheServer(t *testing.T) {
	t.Parallel()
	immediate, deferred := true, false
	sent := []accountprotocol.Plan{
		{ID: "basic", Name: "Basic", QuotaBytes: 10 << 30, IsChargedNow: &deferred, PriceCents: 500, Currency: "USD", Period: accountv1.BillingPeriod_BILLING_PERIOD_MONTH},
		{ID: "basic-yearly", Name: "Basic", QuotaBytes: 10 << 30, IsChargedNow: &immediate, PriceCents: 4800, Currency: "USD", Period: accountv1.BillingPeriod_BILLING_PERIOD_YEAR},
		{ID: "plus", Name: "Plus", QuotaBytes: 100 << 30, PriceCents: 1500, Currency: "USD", IsRecommended: true, UsageMultiple: 5},
	}
	want := []domain.Plan{
		{ID: "basic", Name: "Basic", QuotaBytes: 10 << 30, IsChargedNow: &deferred, PriceCents: 500, Currency: "USD", Period: domain.PeriodMonth},
		{ID: "basic-yearly", Name: "Basic", QuotaBytes: 10 << 30, IsChargedNow: &immediate, PriceCents: 4800, Currency: "USD", Period: domain.PeriodYear},
		{ID: "plus", Name: "Plus", QuotaBytes: 100 << 30, PriceCents: 1500, Currency: "USD", Period: domain.PeriodMonth, IsRecommended: true, UsageMultiple: 5},
	}

	got, err := server.NewSubscriptionAccess(billingClient{plans: sent}).ListPlans(t.Context(), false)

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("ListPlans = (%+v, %v), want %+v", got, err, want)
	}
}

func TestSubscriptionAccess_ListsTheProductsOfTheStoresItKnows(t *testing.T) {
	t.Parallel()
	sent := []accountprotocol.Plan{
		{ID: "plus", StoreProducts: []accountprotocol.StoreProduct{
			{Store: accountv1.SubscriptionStore(99), ProductID: "plus.other", BasePlanID: "monthly"},
			{Store: accountv1.SubscriptionStore_SUBSCRIPTION_STORE_UNSPECIFIED, ProductID: "plus.none", BasePlanID: "monthly"},
			{Store: accountv1.SubscriptionStore_SUBSCRIPTION_STORE_GOOGLE_PLAY, ProductID: "plus", BasePlanID: "monthly"},
			{Store: accountv1.SubscriptionStore_SUBSCRIPTION_STORE_APP_STORE, ProductID: "plus.monthly"},
		}},
		{ID: "max", StoreProducts: []accountprotocol.StoreProduct{{Store: accountv1.SubscriptionStore(99), ProductID: "max.other"}}},
	}
	want := []domain.Plan{
		{ID: "plus", Period: domain.PeriodMonth, StoreProducts: []domain.StoreProduct{
			{Store: domain.StoreGooglePlay, ProductID: "plus", BasePlanID: "monthly"},
			{Store: domain.StoreAppStore, ProductID: "plus.monthly"},
		}},
		{ID: "max", Period: domain.PeriodMonth},
	}

	got, err := server.NewSubscriptionAccess(billingClient{plans: sent}).ListPlans(t.Context(), false)

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("ListPlans = (%+v, %v), want %+v", got, err, want)
	}
}

func TestSubscriptionAccess_RefusesAPeriodItDoesNotKnow(t *testing.T) {
	t.Parallel()
	client := billingClient{plans: []accountprotocol.Plan{{ID: "basic", Period: accountv1.BillingPeriod(42)}}}

	if _, err := server.NewSubscriptionAccess(client).ListPlans(t.Context(), false); err == nil {
		t.Error("ListPlans with an unknown period succeeded, want an error")
	}
}
