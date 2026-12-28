package cloud_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
)

func newUnsubscribedSession(t *testing.T, server *stacktest.Server, device *stacktest.Device) *stacktest.Session {
	t.Helper()
	c := stacktest.NewSession(server, stacktest.NewClock(stacktest.GetStart()), device)
	if err := c.SignIn(t.Context()); err != nil {
		t.Fatal(err)
	}
	return c
}

func checkPhase(t *testing.T, c *stacktest.Session, want subscription.Phase) {
	t.Helper()
	got, err := cloud.NewSubscriptionAccess(c.Cloud).GetSubscription(t.Context())
	if err != nil || got.Phase != want {
		t.Errorf("subscription = %+v, error = %v, want phase %v", got, err, want)
	}
}

func TestCloud_ReadsEachPhaseOfTheSubscriptionTheServerSets(t *testing.T) {
	for phase, want := range map[string]subscription.Phase{
		"none": subscription.PhaseNone, "active": subscription.PhaseActive, "grace": subscription.PhaseGrace,
		"read_only": subscription.PhaseReadOnly, "deleted": subscription.PhaseDeleted,
	} {
		t.Run(phase, func(t *testing.T) {
			c := newUnsubscribedSession(t, stacktest.NewServer(t, stacktest.NewClock(stacktest.GetStart())), stacktest.NewDevice(t))
			c.SetPhase(t, phase)

			checkPhase(t, c, want)
		})
	}
}

func TestCloud_ReadsTheSubscriptionThatAnotherDeviceOfTheAccountBought(t *testing.T) {
	server := stacktest.NewServer(t, stacktest.NewClock(stacktest.GetStart()))
	laptop := stacktest.NewDevice(t)
	phone := laptop.AddDevice(t)
	first, second := newUnsubscribedSession(t, server, laptop), newUnsubscribedSession(t, server, phone)
	first.Subscribe(t, server.Stack, "prod_plus")

	checkPhase(t, second, subscription.PhaseActive)
}
