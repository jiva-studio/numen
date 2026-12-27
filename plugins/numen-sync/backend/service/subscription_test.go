package service_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1/accountv1connect"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/service"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
)

func newBillingWorld(t *testing.T) *world {
	t.Helper()
	clock := synctest.NewClock(synctest.GetStart())
	server := synctest.NewServer(t, clock)
	words := synctest.NewWords(t)
	return &world{server: server, clock: clock, words: words, c: synctest.NewUnsubscribedComputer(t, server, clock, "Test", words)}
}

func TestGetSubscription_ReportsNoPhaseAndAsksNoServerWhenThisDeviceHasNoIdentity(t *testing.T) {
	w := newBillingWorld(t)
	w.c.Fake.RemoveIdentity()
	backend := service.NewBackend(w.c.SyncDeps())

	got, err := backend.Subscription.GetSubscription(t.Context(), api.GetSubscriptionRequest{})
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got, api.GetSubscriptionResponse{}) {
		t.Errorf("response = %+v, want no identity, no phase and no times", got)
	}
	if calls := w.server.CountCalls(accountv1connect.SubscriptionServiceGetSubscriptionProcedure); calls != 0 {
		t.Errorf("the server ran %d subscription calls, want none", calls)
	}
}

func TestGetSubscription_ReportsNoSubscriptionForANewAccount(t *testing.T) {
	w := newBillingWorld(t)
	backend := service.NewBackend(w.c.SyncDeps())

	got, err := backend.Subscription.GetSubscription(t.Context(), api.GetSubscriptionRequest{})
	if err != nil {
		t.Fatal(err)
	}

	if want := (api.GetSubscriptionResponse{HasIdentity: true, IsSyncChosen: true, Phase: api.PhaseNone}); !reflect.DeepEqual(got, want) {
		t.Errorf("response = %+v, want %+v", got, want)
	}
}

func TestGetSubscription_ReportsTheActivePhase(t *testing.T) {
	w := newWorld(t)
	backend := service.NewBackend(w.c.SyncDeps())

	got, err := backend.Subscription.GetSubscription(t.Context(), api.GetSubscriptionRequest{})
	if err != nil {
		t.Fatal(err)
	}

	if want := (api.GetSubscriptionResponse{HasIdentity: true, IsSyncChosen: true, Phase: api.PhaseActive}); got != want {
		t.Errorf("response = %+v, want %+v", got, want)
	}
}

func TestGetSubscription_ReportsEachPhaseTheServerSets(t *testing.T) {
	for name, one := range map[string]struct {
		admin string
		want  api.Phase
	}{
		"grace":     {admin: "grace", want: api.PhaseGrace},
		"read only": {admin: "read_only", want: api.PhaseReadOnly},
		"deleted":   {admin: "deleted", want: api.PhaseDeleted},
		"none":      {admin: "none", want: api.PhaseNone},
	} {
		w := newBillingWorld(t)
		w.c.SetPhase(t, one.admin)
		backend := service.NewBackend(w.c.SyncDeps())

		got, err := backend.Subscription.GetSubscription(t.Context(), api.GetSubscriptionRequest{})
		if err != nil {
			t.Fatal(err)
		}

		if got.Phase != one.want || !got.HasIdentity {
			t.Errorf("%s: response = %+v, want phase %s", name, got, one.want)
		}
	}
}

func TestGetSubscription_ReturnsTheErrorOfAServerThatIsAway(t *testing.T) {
	w := newBillingWorld(t)
	w.server.SetDown(true)
	backend := service.NewBackend(w.c.SyncDeps())

	_, err := backend.Subscription.GetSubscription(t.Context(), api.GetSubscriptionRequest{})

	if !errors.Is(err, accountprotocol.ErrUnreachable) && !errors.Is(err, sessiondomain.ErrUnreachable) {
		t.Errorf("error = %v, want an unreachable server", err)
	}
}

func TestGetStatus_DoesNotSayTheSyncStoppedForAReadOnlySubscription(t *testing.T) {
	w := newBillingWorld(t)
	w.c.SetPhase(t, "read_only")
	before := w.server.CountCalls(accountv1connect.SubscriptionServiceGetSubscriptionProcedure)
	backend := service.NewBackend(w.c.SyncDeps())

	status, err := backend.Vaults.GetStatus(t.Context(), api.GetStatusRequest{})
	if err != nil {
		t.Fatal(err)
	}

	if status.StopReason != "" {
		t.Errorf("stop reason = %q, want none", status.StopReason)
	}
	if calls := w.server.CountCalls(accountv1connect.SubscriptionServiceGetSubscriptionProcedure) - before; calls != 0 {
		t.Errorf("GetStatus ran %d subscription calls, want none", calls)
	}
}

func payFor(t *testing.T, w *world, plan string) {
	t.Helper()
	w.c.Subscribe(t, w.server.Stack, plan)
}

func TestGetSubscription_ReportsTheActivePhaseAfterThePersonPaid(t *testing.T) {
	w := newBillingWorld(t)
	backend := service.NewBackend(w.c.SyncDeps())

	payFor(t, w, "prod_plus")

	got, err := backend.Subscription.GetSubscription(t.Context(), api.GetSubscriptionRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Phase != api.PhaseActive {
		t.Errorf("response = %+v, want the active phase", got)
	}
}

func TestGetSubscription_ShowsTheSecondDeviceOfTheAccountTheSubscriptionTheFirstOneBought(t *testing.T) {
	w := newBillingWorld(t)
	other := synctest.NewSecondComputer(t, w.server, w.clock, "Other", w.words, w.c)
	second := service.NewBackend(other.SyncDeps())
	payFor(t, w, "prod_plus")

	got, err := second.Subscription.GetSubscription(t.Context(), api.GetSubscriptionRequest{})
	if err != nil {
		t.Fatal(err)
	}

	if got.Phase != api.PhaseActive {
		t.Errorf("the second device sees phase %q, want active", got.Phase)
	}
}
