package subscription_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	domain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/subscription"
)

type server struct {
	state accountprotocol.Subscription
	err   error
}

func (s server) GetSubscription(context.Context) (accountprotocol.Subscription, error) {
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

		got, err := subscription.NewReadSubscription(subscription.Deps{Subscriptions: cloud.NewSubscriptionAccess(server{state: state})}).Execute(t.Context())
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

	_, err := subscription.NewReadSubscription(subscription.Deps{Subscriptions: cloud.NewSubscriptionAccess(server{state: state})}).Execute(t.Context())

	if err == nil {
		t.Error("Execute of an unknown phase succeeded, want an error")
	}
}

func TestReadSubscription_ReturnsTheErrorOfTheServer(t *testing.T) {
	_, err := subscription.NewReadSubscription(subscription.Deps{Subscriptions: cloud.NewSubscriptionAccess(server{err: accountprotocol.ErrUnreachable})}).Execute(t.Context())

	if !errors.Is(err, accountprotocol.ErrUnreachable) {
		t.Errorf("error = %v, want ErrUnreachable", err)
	}
}

func TestReadSubscription_ReturnsThePlanTheQuotaAndTheUsedBytes(t *testing.T) {
	state := accountprotocol.Subscription{
		Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, PlanID: "plus", QuotaBytes: 100 << 30, UsedBytes: 2 << 30,
	}

	got, err := subscription.NewReadSubscription(subscription.Deps{Subscriptions: cloud.NewSubscriptionAccess(server{state: state})}).Execute(t.Context())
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

	got, err := subscription.NewReadSubscription(subscription.Deps{Subscriptions: cloud.NewSubscriptionAccess(server{state: state})}).Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if got.UsedBytes != 20<<30 || got.QuotaBytes != 10<<30 {
		t.Errorf("state = %+v, want 20 GiB used of 10 GiB without a clamp", got)
	}
}

func TestReadSubscription_KeepsThePlanOfAnEndedSubscription(t *testing.T) {
	state := accountprotocol.Subscription{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_READ_ONLY, PlanID: "plus", QuotaBytes: 100 << 30}

	got, err := subscription.NewReadSubscription(subscription.Deps{Subscriptions: cloud.NewSubscriptionAccess(server{state: state})}).Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if got.Phase != domain.PhaseReadOnly || got.PlanID != "plus" || got.QuotaBytes != 100<<30 {
		t.Errorf("state = %+v, want read only on the plan plus", got)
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

		got, err := subscription.NewReadSubscription(subscription.Deps{Subscriptions: cloud.NewSubscriptionAccess(server{state: state})}).Execute(t.Context())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if got.Role != one.wantRole || !slices.Equal(got.Actions, one.wantActions) {
			t.Errorf("%s: role %v and actions %v, want %v and %v", name, got.Role, got.Actions, one.wantRole, one.wantActions)
		}
	}
}

// askedServer is the server of a subscription that records whether each read asked for an answer from the server.
type askedServer struct {
	server
	asked []bool
}

func (s *askedServer) GetSubscription(ctx context.Context) (accountprotocol.Subscription, error) {
	s.asked = append(s.asked, ports.IsFreshAsked(ctx))
	return s.state, s.err
}

type quietHealth struct{}

func (quietHealth) Report(context.Context, health.Item) error { return nil }

func (quietHealth) Clear(context.Context, string) error { return nil }

type subscriptionServer interface {
	GetSubscription(ctx context.Context) (accountprotocol.Subscription, error)
}

func newWarn(remote subscriptionServer, reports ports.Health) *subscription.Warn {
	return subscription.NewWarn(subscription.WarnDeps{
		Subscriptions: cloud.NewSubscriptionAccess(remote), Health: reports, AccountPluginID: accountprotocol.AccountPluginID,
	})
}

func TestWarn_ReadsTheSubscriptionFromTheServer(t *testing.T) {
	remote := &askedServer{server: server{state: accountprotocol.Subscription{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_READ_ONLY}}}

	if err := newWarn(remote, quietHealth{}).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(remote.asked, []bool{true}) {
		t.Errorf("reads asked from the server = %v, want one: an end of the subscription has no hint", remote.asked)
	}
}

type recordingHealth struct {
	items   []health.Item
	cleared []string
}

func (h *recordingHealth) Report(_ context.Context, item health.Item) error {
	h.items = append(h.items, item)
	return nil
}

func (h *recordingHealth) Clear(_ context.Context, key string) error {
	h.cleared = append(h.cleared, key)
	return nil
}

func TestWarn_OffersToEnableNumenAccountWithTheWarning(t *testing.T) {
	for _, phase := range []accountv1.SubscriptionPhase{
		accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_NONE, accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_READ_ONLY,
	} {
		remote := &askedServer{server: server{state: accountprotocol.Subscription{Phase: phase}}}
		reports := &recordingHealth{}

		if err := newWarn(remote, reports).Execute(t.Context()); err != nil {
			t.Fatal(err)
		}

		if len(reports.items) != 1 {
			t.Fatalf("%v: items = %+v, want the warning", phase, reports.items)
		}
		action := reports.items[0].Action
		if action == nil || action.Command != "app:plugin.enable" || action.Values["plugin"] != "md.numen.account" || action.Title != domain.EnableAccountTitle {
			t.Errorf("%v: action = %+v, want the one that enables Numen Account", phase, action)
		}
	}
}

func TestWarn_NamesTheEndOfTheWritesInAWarningOfTheGrace(t *testing.T) {
	remote := server{state: accountprotocol.Subscription{
		Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_GRACE, WritesEnd: time.Date(2026, time.November, 27, 12, 0, 0, 0, time.UTC),
	}}
	reports := &recordingHealth{}

	if err := newWarn(remote, reports).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if len(reports.items) != 1 {
		t.Fatalf("items = %+v, want the warning", reports.items)
	}
	item := reports.items[0]
	if item.Severity != health.Warning || item.Text != "health.subscriptionGrace" || item.Params["until"] != "1795780800000" {
		t.Errorf("item = %+v, want a warning with the day the writes end", item)
	}
}

func TestWarn_ClearsTheWarningOnlyForAnActiveSubscriptionOrADeviceWithoutAnAccount(t *testing.T) {
	phase := func(phase accountv1.SubscriptionPhase) server {
		return server{state: accountprotocol.Subscription{Phase: phase}}
	}
	for name, one := range map[string]struct {
		server    server
		wantClear bool
	}{
		"active":         {server: phase(accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE), wantClear: true},
		"grace":          {server: phase(accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_GRACE)},
		"read only":      {server: phase(accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_READ_ONLY)},
		"a failed read":  {server: server{err: accountprotocol.ErrUnreachable}},
		"no identity":    {server: server{err: session.ErrNoIdentity}, wantClear: true},
		"no Numen Sync":  {server: server{err: session.ErrSyncNotChosen}, wantClear: true},
		"a refused call": {server: server{err: accountprotocol.ErrUnauthenticated}},
	} {
		reports := &recordingHealth{}

		err := newWarn(one.server, reports).Execute(t.Context())

		if !errors.Is(err, one.server.err) {
			t.Errorf("%s: error = %v, want %v", name, err, one.server.err)
		}
		if isCleared := slices.Equal(reports.cleared, []string{domain.WarningKey}); isCleared != one.wantClear {
			t.Errorf("%s: cleared = %v, want the warning cleared %v", name, reports.cleared, one.wantClear)
		}
	}
}
