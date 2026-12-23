package subscription_test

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
	serveradapter "github.com/jiva-studio/numen/plugins/numen-account/backend/internal/adapter/server"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/subscription"
)

type server struct {
	state    accountprotocol.Subscription
	checkout string
	plans    []accountprotocol.Plan
	err      error
}

func (s server) GetSubscription(context.Context) (accountprotocol.Subscription, error) {
	return s.state, s.err
}

func (s server) CreateCheckout(context.Context, string, string) (string, error) {
	return s.checkout, s.err
}

func (s server) CreatePortalSession(context.Context) (string, error) { return "", s.err }

func (s server) ListPlans(context.Context) ([]accountprotocol.Plan, error) { return s.plans, s.err }

func (s server) LinkSubscription(context.Context, string) (accountprotocol.Subscription, error) {
	return s.state, s.err
}

func (s server) UnlinkSubscription(context.Context, string) (accountprotocol.Subscription, error) {
	return s.state, s.err
}

func (s server) ResumeSubscription(context.Context, string) (accountprotocol.Subscription, error) {
	return s.state, s.err
}

func (s server) ChangePlan(context.Context, string, string) (accountprotocol.Subscription, error) {
	return s.state, s.err
}

func TestReadSubscription_ReturnsThePhaseAndTheTimesTheServerSent(t *testing.T) {
	periodEnd := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	for name, one := range map[string]struct {
		wire accountv1.SubscriptionPhase
		want domain.Phase
	}{
		"none":      {wire: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_NONE, want: domain.PhaseNone},
		"active":    {wire: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, want: domain.PhaseActive},
		"grace":     {wire: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_GRACE, want: domain.PhaseGrace},
		"read only": {wire: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_READ_ONLY, want: domain.PhaseReadOnly},
		"deleted":   {wire: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_DELETED, want: domain.PhaseDeleted},
	} {
		state := accountprotocol.Subscription{Phase: one.wire, PeriodEnd: periodEnd, WritesEnd: periodEnd.Add(7 * 24 * time.Hour), DeleteAt: periodEnd.Add(60 * 24 * time.Hour)}

		got, err := subscription.NewReadSubscription(subscription.Deps{Subscriptions: serveradapter.NewSubscriptionAccess(server{state: state})}).Execute(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		if got.Phase != one.want || !got.PeriodEnd.Equal(state.PeriodEnd) || !got.WritesEnd.Equal(state.WritesEnd) || !got.DeleteAt.Equal(state.DeleteAt) {
			t.Errorf("%s: state = %+v, want phase %v with the times of the server", name, got, one.want)
		}
	}
}

func TestReadSubscription_RefusesAPhaseItDoesNotKnow(t *testing.T) {
	state := accountprotocol.Subscription{Phase: accountv1.SubscriptionPhase(42)}

	_, err := subscription.NewReadSubscription(subscription.Deps{Subscriptions: serveradapter.NewSubscriptionAccess(server{state: state})}).Execute(t.Context())

	if err == nil {
		t.Error("Execute of an unknown phase succeeded, want an error")
	}
}

func TestReadSubscription_ReturnsTheErrorOfTheServer(t *testing.T) {
	_, err := subscription.NewReadSubscription(subscription.Deps{Subscriptions: serveradapter.NewSubscriptionAccess(server{err: session.ErrUnreachable})}).Execute(t.Context())

	if !errors.Is(err, session.ErrUnreachable) {
		t.Errorf("error = %v, want ErrUnreachable", err)
	}
}

func TestCreateCheckout_ReturnsTheAddressOfThePaymentPage(t *testing.T) {
	got, err := subscription.NewCreateCheckout(server{checkout: "https://pay.example/checkout/abc"}, nil).Execute(t.Context(), "plus", "buy-plus")

	if err != nil || got != "https://pay.example/checkout/abc" {
		t.Errorf("url = %q, error = %v, want the address of the server", got, err)
	}
}

func TestCreateCheckout_ReturnsAlreadySubscribedAndBillingUnavailableAsTheServerSentThem(t *testing.T) {
	for _, want := range []error{accountprotocol.ErrAlreadySubscribed, accountprotocol.ErrBillingUnavailable} {
		_, err := subscription.NewCreateCheckout(server{err: want}, nil).Execute(t.Context(), "plus", "buy-plus")

		if !errors.Is(err, want) {
			t.Errorf("error = %v, want %v", err, want)
		}
	}
}

func TestReadSubscription_ReturnsThePlanTheQuotaAndTheUsedBytes(t *testing.T) {
	state := accountprotocol.Subscription{
		Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, PlanID: "plus", QuotaBytes: 100 << 30, UsedBytes: 2 << 30,
	}

	got, err := subscription.NewReadSubscription(subscription.Deps{Subscriptions: serveradapter.NewSubscriptionAccess(server{state: state})}).Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if got.PlanID != "plus" || got.QuotaBytes != 100<<30 || got.UsedBytes != 2<<30 {
		t.Errorf("state = %+v, want the plan plus with 2 GiB of 100 GiB used", got)
	}
}

func TestReadSubscription_KeepsTheUsedBytesAboveTheQuota(t *testing.T) {
	state := accountprotocol.Subscription{
		Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, PlanID: "basic", QuotaBytes: 10 << 30, UsedBytes: 20 << 30,
	}

	got, err := subscription.NewReadSubscription(subscription.Deps{Subscriptions: serveradapter.NewSubscriptionAccess(server{state: state})}).Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if got.UsedBytes != 20<<30 || got.QuotaBytes != 10<<30 {
		t.Errorf("state = %+v, want 20 GiB used of 10 GiB without a clamp", got)
	}
}

func TestReadSubscription_KeepsThePlanOfAnEndedSubscription(t *testing.T) {
	state := accountprotocol.Subscription{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_READ_ONLY, PlanID: "plus", QuotaBytes: 100 << 30}

	got, err := subscription.NewReadSubscription(subscription.Deps{Subscriptions: serveradapter.NewSubscriptionAccess(server{state: state})}).Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if got.Phase != domain.PhaseReadOnly || got.PlanID != "plus" || got.QuotaBytes != 100<<30 {
		t.Errorf("state = %+v, want read only on the plan plus", got)
	}
}

func TestListPlans_ReturnsThePlansInTheOrderOfTheServer(t *testing.T) {
	immediate, deferred := true, false
	plans := []accountprotocol.Plan{
		{ID: "basic", Name: "Basic", QuotaBytes: 10 << 30, IsChargedNow: &deferred, PriceCents: 500, Currency: "USD", Period: accountv1.BillingPeriod_BILLING_PERIOD_MONTH},
		{ID: "basic-yearly", Name: "Basic", QuotaBytes: 10 << 30, IsChargedNow: &immediate, PriceCents: 4800, Currency: "USD", Period: accountv1.BillingPeriod_BILLING_PERIOD_YEAR},
		{ID: "plus", Name: "Plus", QuotaBytes: 100 << 30, PriceCents: 1500, Currency: "USD", IsRecommended: true, UsageMultiple: 5},
	}

	got, err := subscription.NewListPlans(subscription.Deps{Subscriptions: serveradapter.NewSubscriptionAccess(server{plans: plans})}).Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	want := []domain.Plan{
		{ID: "basic", Name: "Basic", QuotaBytes: 10 << 30, IsChargedNow: &deferred, PriceCents: 500, Currency: "USD", Period: domain.PeriodMonth},
		{ID: "basic-yearly", Name: "Basic", QuotaBytes: 10 << 30, IsChargedNow: &immediate, PriceCents: 4800, Currency: "USD", Period: domain.PeriodYear},
		{ID: "plus", Name: "Plus", QuotaBytes: 100 << 30, PriceCents: 1500, Currency: "USD", Period: domain.PeriodMonth, IsRecommended: true, UsageMultiple: 5},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("plans = %+v, want %+v", got, want)
	}
}

func TestListPlans_KeepsTheProductsOfTheStoresItKnows(t *testing.T) {
	plans := []accountprotocol.Plan{
		{ID: "plus", StoreProducts: []accountprotocol.StoreProduct{
			{Store: accountv1.SubscriptionStore(99), ProductID: "plus.other", BasePlanID: "monthly"},
			{Store: accountv1.SubscriptionStore_SUBSCRIPTION_STORE_GOOGLE_PLAY, ProductID: "plus", BasePlanID: "monthly"},
			{Store: accountv1.SubscriptionStore_SUBSCRIPTION_STORE_APP_STORE, ProductID: "plus.monthly"},
		}},
		{ID: "max", StoreProducts: []accountprotocol.StoreProduct{{Store: accountv1.SubscriptionStore(99), ProductID: "max.other"}}},
	}

	got, err := subscription.NewListPlans(subscription.Deps{Subscriptions: serveradapter.NewSubscriptionAccess(server{plans: plans})}).Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	want := []domain.Plan{
		{ID: "plus", Period: domain.PeriodMonth, StoreProducts: []domain.StoreProduct{
			{Store: domain.StoreGooglePlay, ProductID: "plus", BasePlanID: "monthly"},
			{Store: domain.StoreAppStore, ProductID: "plus.monthly"},
		}},
		{ID: "max", Period: domain.PeriodMonth},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("plans = %+v, want %+v", got, want)
	}
}

func TestListPlans_RefusesAPeriodItDoesNotKnow(t *testing.T) {
	plans := []accountprotocol.Plan{{ID: "basic", Name: "Basic", QuotaBytes: 10 << 30, PriceCents: 500, Currency: "USD", Period: accountv1.BillingPeriod(42)}}

	_, err := subscription.NewListPlans(subscription.Deps{Subscriptions: serveradapter.NewSubscriptionAccess(server{plans: plans})}).Execute(t.Context())

	if err == nil {
		t.Error("Execute of an unknown period succeeded, want an error")
	}
}

func TestListPlans_ReturnsTheErrorOfTheServer(t *testing.T) {
	_, err := subscription.NewListPlans(subscription.Deps{Subscriptions: serveradapter.NewSubscriptionAccess(server{err: accountprotocol.ErrBillingUnavailable})}).Execute(t.Context())

	if !errors.Is(err, accountprotocol.ErrBillingUnavailable) {
		t.Errorf("error = %v, want ErrBillingUnavailable", err)
	}
}

func TestChangePlan_ReturnsTheSubscriptionAfterTheChange(t *testing.T) {
	state := accountprotocol.Subscription{
		Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, PlanID: "pro", QuotaBytes: 250 << 30, UsedBytes: 1 << 30,
	}

	got, err := subscription.NewChangePlan(subscription.Deps{Subscriptions: serveradapter.NewSubscriptionAccess(server{state: state})}).Execute(t.Context(), "pro", "change-to-pro")
	if err != nil {
		t.Fatal(err)
	}

	if got.Phase != domain.PhaseActive || got.PlanID != "pro" || got.QuotaBytes != 250<<30 || got.UsedBytes != 1<<30 {
		t.Errorf("state = %+v, want active on the plan pro with 250 GiB", got)
	}
}

func TestChangePlan_ReturnsServerErrorsUnchanged(t *testing.T) {
	for _, want := range []error{
		accountprotocol.ErrNoActiveSubscription, accountprotocol.ErrSamePlan, accountprotocol.ErrUnknownPlan, accountprotocol.ErrBillingUnavailable, session.ErrUnreachable,
	} {
		_, err := subscription.NewChangePlan(subscription.Deps{Subscriptions: serveradapter.NewSubscriptionAccess(server{err: want})}).Execute(t.Context(), "plus", "change-to-plus")

		if !errors.Is(err, want) {
			t.Errorf("error = %v, want %v", err, want)
		}
	}
}

func TestLinkSubscription_ReturnsTheSubscriptionOfTheAccount(t *testing.T) {
	state := accountprotocol.Subscription{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, PlanID: "plus", QuotaBytes: 100 << 30}

	got, err := subscription.NewLinkSubscription(subscription.Deps{Subscriptions: serveradapter.NewSubscriptionAccess(server{state: state})}).Execute(t.Context(), "key")
	if err != nil {
		t.Fatal(err)
	}

	if got.Phase != domain.PhaseActive || got.PlanID != "plus" || got.QuotaBytes != 100<<30 {
		t.Errorf("state = %+v, want active on the plan plus with 100 GiB", got)
	}
}

func TestLinkSubscription_ReturnsTheWaitOfTheLimit(t *testing.T) {
	refusing := server{err: session.RateLimitedError{RetryAfter: 90 * time.Second}}
	_, err := subscription.NewLinkSubscription(subscription.Deps{Subscriptions: serveradapter.NewSubscriptionAccess(refusing)}).Execute(t.Context(), "key")

	limited, ok := errors.AsType[domain.KeyRateLimitedError](err)
	if !ok || limited.RetryAfter != 90*time.Second {
		t.Errorf("error = %v, want KeyRateLimitedError after 90 seconds", err)
	}
}

func TestReadSubscription_ReturnsTheRoleAndTheActionsTheServerSent(t *testing.T) {
	for name, one := range map[string]struct {
		role        accountv1.SubscriptionRole
		actions     []accountv1.SubscriptionAction
		wantRole    domain.Role
		wantActions []domain.Action
	}{
		"owner": {
			role:        accountv1.SubscriptionRole_SUBSCRIPTION_ROLE_OWNER,
			actions:     []accountv1.SubscriptionAction{accountv1.SubscriptionAction_SUBSCRIPTION_ACTION_CHANGE_PLAN, accountv1.SubscriptionAction_SUBSCRIPTION_ACTION_OPEN_BILLING_PORTAL},
			wantRole:    domain.RoleOwner,
			wantActions: []domain.Action{domain.ActionChangePlan, domain.ActionOpenBillingPortal},
		},
		"member": {
			role:        accountv1.SubscriptionRole_SUBSCRIPTION_ROLE_MEMBER,
			actions:     []accountv1.SubscriptionAction{accountv1.SubscriptionAction_SUBSCRIPTION_ACTION_UNLINK},
			wantRole:    domain.RoleMember,
			wantActions: []domain.Action{domain.ActionUnlink},
		},
		"nothing sent": {role: accountv1.SubscriptionRole_SUBSCRIPTION_ROLE_UNSPECIFIED, actions: nil, wantRole: domain.RoleNone, wantActions: nil},
		"unknown role": {role: accountv1.SubscriptionRole(99), actions: nil, wantRole: domain.RoleNone, wantActions: nil},
		"unspecified action": {
			role: accountv1.SubscriptionRole_SUBSCRIPTION_ROLE_OWNER, actions: []accountv1.SubscriptionAction{accountv1.SubscriptionAction_SUBSCRIPTION_ACTION_UNSPECIFIED},
			wantRole: domain.RoleOwner, wantActions: nil,
		},
		"unknown action kept out": {
			role:        accountv1.SubscriptionRole_SUBSCRIPTION_ROLE_OWNER,
			actions:     []accountv1.SubscriptionAction{accountv1.SubscriptionAction(99), accountv1.SubscriptionAction_SUBSCRIPTION_ACTION_CHANGE_PLAN},
			wantRole:    domain.RoleOwner,
			wantActions: []domain.Action{domain.ActionChangePlan},
		},
	} {
		state := accountprotocol.Subscription{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, Role: one.role, Actions: one.actions}

		got, err := subscription.NewReadSubscription(subscription.Deps{Subscriptions: serveradapter.NewSubscriptionAccess(server{state: state})}).Execute(t.Context())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if got.Role != one.wantRole || !slices.Equal(got.Actions, one.wantActions) {
			t.Errorf("%s: role %v and actions %v, want %v and %v", name, got.Role, got.Actions, one.wantRole, one.wantActions)
		}
	}
}

func TestUnlinkSubscription_ReturnsTheSubscriptionOfTheAccountAfterTheRelease(t *testing.T) {
	state := accountprotocol.Subscription{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_NONE, Role: accountv1.SubscriptionRole_SUBSCRIPTION_ROLE_UNSPECIFIED}

	got, err := subscription.NewUnlinkSubscription(subscription.Deps{Subscriptions: serveradapter.NewSubscriptionAccess(server{state: state})}).Execute(t.Context(), "leave-the-family")
	if err != nil {
		t.Fatal(err)
	}

	if got.Phase != domain.PhaseNone || got.Role != domain.RoleNone || len(got.Actions) != 0 {
		t.Errorf("state = %+v, want none with no role and no actions", got)
	}
}

func TestUnlinkSubscription_ReturnsServerErrorsUnchanged(t *testing.T) {
	want := session.ErrUnreachable

	_, err := subscription.NewUnlinkSubscription(subscription.Deps{Subscriptions: serveradapter.NewSubscriptionAccess(server{err: want})}).Execute(t.Context(), "leave-the-family")

	if !errors.Is(err, want) {
		t.Errorf("error = %v, want %v", err, want)
	}
}

// askedServer is the server of a subscription that records whether each read asked for an answer from the server.

func TestLinkSubscription_ReturnsServerErrorsUnchanged(t *testing.T) {
	state := accountprotocol.Subscription{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, PlanID: "plus"}
	for _, want := range []error{accountprotocol.ErrKeyNotFound, accountprotocol.ErrKeyUsed, session.ErrUnreachable} {
		got, err := subscription.NewLinkSubscription(subscription.Deps{Subscriptions: serveradapter.NewSubscriptionAccess(server{state: state, err: want})}).Execute(t.Context(), "key")

		if !errors.Is(err, want) || got.PlanID != "" {
			t.Errorf("Execute = %+v, %v; want %v and no subscription", got, err, want)
		}
	}
}

func TestReadSubscription_ReturnsTheStoreTheServerSentAndAnUnknownOneAsOther(t *testing.T) {
	for name, one := range map[string]struct {
		wire accountv1.SubscriptionStore
		want domain.Store
	}{
		"nothing sent":  {wire: accountv1.SubscriptionStore_SUBSCRIPTION_STORE_UNSPECIFIED, want: domain.StoreNone},
		"website":       {wire: accountv1.SubscriptionStore_SUBSCRIPTION_STORE_WEBSITE, want: domain.StoreWebsite},
		"Google Play":   {wire: accountv1.SubscriptionStore_SUBSCRIPTION_STORE_GOOGLE_PLAY, want: domain.StoreGooglePlay},
		"App Store":     {wire: accountv1.SubscriptionStore_SUBSCRIPTION_STORE_APP_STORE, want: domain.StoreAppStore},
		"unknown store": {wire: accountv1.SubscriptionStore(99), want: domain.StoreOther},
	} {
		state := accountprotocol.Subscription{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, Store: one.wire}

		got, err := subscription.NewReadSubscription(subscription.Deps{Subscriptions: serveradapter.NewSubscriptionAccess(server{state: state})}).Execute(t.Context())
		if err != nil {
			t.Errorf("%s: %v, want the store without an error", name, err)
		}

		if got.Store != one.want {
			t.Errorf("%s: store = %v, want %v", name, got.Store, one.want)
		}
	}
}

func TestReadSubscription_ReturnsWhetherAPaymentFailed(t *testing.T) {
	for _, want := range []bool{true, false} {
		state := accountprotocol.Subscription{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_READ_ONLY, IsPaymentFailed: want}

		got, err := subscription.NewReadSubscription(subscription.Deps{Subscriptions: serveradapter.NewSubscriptionAccess(server{state: state})}).Execute(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		if got.IsPaymentFailed != want {
			t.Errorf("failed payment = %v, want %v", got.IsPaymentFailed, want)
		}
	}
}
