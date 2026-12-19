package service_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	sessiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/service"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
)

func newBillingWorld(t *testing.T) *world {
	t.Helper()
	clock := synctest.NewClock(synctest.GetStart())
	server := synctest.NewServer(t, clock)
	words := synctest.NewWords(t)
	return &world{server: server, clock: clock, words: words, c: synctest.NewUnsubscribedComputer(t, server, clock, "Test", words)}
}

func rfc3339(at time.Time) string { return at.UTC().Format(time.RFC3339) }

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
	if calls := w.server.CountCalls(syncv1connect.SubscriptionServiceGetSubscriptionProcedure); calls != 0 {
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

func TestGetSubscription_ReportsTheActivePhaseWithTheTimesAsRFC3339(t *testing.T) {
	w := newWorld(t)
	backend := service.NewBackend(w.c.SyncDeps())

	got, err := backend.Subscription.GetSubscription(t.Context(), api.GetSubscriptionRequest{})
	if err != nil {
		t.Fatal(err)
	}

	periodEnd := w.clock.Now().Add(30 * 24 * time.Hour)
	want := api.GetSubscriptionResponse{
		HasIdentity: true, IsSyncChosen: true, Phase: api.PhaseActive, PeriodEndAt: rfc3339(periodEnd),
		WritesEndAt: rfc3339(periodEnd.Add(7 * 24 * time.Hour)), DeleteAt: rfc3339(periodEnd.Add(60 * 24 * time.Hour)),
		Plan: "prod_basic", QuotaBytes: 10 << 30,
		Role: api.RoleOwner, Actions: []api.Action{api.ActionOpenBillingPortal, api.ActionChangePlan},
	}
	if !reflect.DeepEqual(got, want) {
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
		if one.want != api.PhaseNone && (got.PeriodEndAt == "" || got.WritesEndAt == "" || got.DeleteAt == "") {
			t.Errorf("%s: response = %+v, want the three times", name, got)
		}
	}
}

func TestGetSubscription_ReturnsTheErrorOfAServerThatIsAway(t *testing.T) {
	w := newBillingWorld(t)
	w.server.SetDown(true)
	backend := service.NewBackend(w.c.SyncDeps())

	_, err := backend.Subscription.GetSubscription(t.Context(), api.GetSubscriptionRequest{})

	if !errors.Is(err, syncprotocol.ErrUnreachable) && !errors.Is(err, sessiondomain.ErrUnreachable) {
		t.Errorf("error = %v, want an unreachable server", err)
	}
}

func TestGetStatus_ReportsNoSubscriptionItem(t *testing.T) {
	w := newBillingWorld(t)
	w.c.SetPhase(t, "read_only")
	before := w.server.CountCalls(syncv1connect.SubscriptionServiceGetSubscriptionProcedure)
	backend := service.NewBackend(w.c.SyncDeps())

	status, err := backend.Vaults.GetStatus(t.Context(), api.GetStatusRequest{})
	if err != nil {
		t.Fatal(err)
	}

	if len(status.Items) != 0 {
		t.Errorf("items = %+v, want none", status.Items)
	}
	if calls := w.server.CountCalls(syncv1connect.SubscriptionServiceGetSubscriptionProcedure) - before; calls != 0 {
		t.Errorf("GetStatus ran %d subscription calls, want none", calls)
	}
}

const gib = 1 << 30

func payFor(t *testing.T, w *world, plan string) {
	t.Helper()
	w.c.Subscribe(t, w.server.Stack, plan)
}

func TestGetSubscription_ReportsThePlanAfterThePersonPaidForIt(t *testing.T) {
	w := newBillingWorld(t)
	backend := service.NewBackend(w.c.SyncDeps())

	payFor(t, w, "prod_plus")

	got, err := backend.Subscription.GetSubscription(t.Context(), api.GetSubscriptionRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Plan != "prod_plus" || got.QuotaBytes != 100*gib || got.UsedBytes != 0 {
		t.Errorf("response = %+v, want the plan plus with 100 GiB and nothing used", got)
	}
}

func TestGetSubscription_ReportsTheUsedBytes(t *testing.T) {
	w := newBillingWorld(t)
	backend := service.NewBackend(w.c.SyncDeps())
	payFor(t, w, "prod_plus")
	w.c.Connect(t, "Test")
	w.c.WriteFileOfSize("Test", "Notes/Big.md", 1<<20)
	if err := w.c.Sync(t.Context(), "Test"); err != nil {
		t.Fatal(err)
	}

	got, err := backend.Subscription.GetSubscription(t.Context(), api.GetSubscriptionRequest{})
	if err != nil {
		t.Fatal(err)
	}

	if got.UsedBytes == 0 || got.QuotaBytes != 100*gib {
		t.Errorf("response = %+v, want some bytes used of 100 GiB", got)
	}
}

func TestGetSubscription_ShowsTheSecondDeviceOfTheAccountTheSubscriptionTheFirstOneBought(t *testing.T) {
	w := newBillingWorld(t)
	other := synctest.NewSecondComputer(t, w.server, w.clock, "Other", w.words)
	second := service.NewBackend(other.SyncDeps())
	payFor(t, w, "prod_plus")

	got, err := second.Subscription.GetSubscription(t.Context(), api.GetSubscriptionRequest{})
	if err != nil {
		t.Fatal(err)
	}

	if got.Phase != api.PhaseActive || got.Plan != "prod_plus" {
		t.Errorf("the second device sees phase %q and plan %q, want active and prod_plus", got.Phase, got.Plan)
	}
}
