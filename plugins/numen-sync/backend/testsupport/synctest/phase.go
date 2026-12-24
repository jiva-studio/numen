package synctest

import (
	"context"
	"testing"
	"time"

	domain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

type phaseSource struct {
	ports.Subscriptions

	subscription domain.State
}

func (p phaseSource) GetSubscription(context.Context) (domain.State, error) {
	return p.subscription, nil
}

func (c *Computer) getSubscriptions() ports.Subscriptions {
	if c.subscriptions == nil {
		return cloud.NewSubscriptionAccess(c.Cloud)
	}
	return c.subscriptions
}

// ShowPhase makes the plugin of this computer read the phase from a source of the test, while the server keeps the subscription of the account as it is: the
// server clock cannot move the account past its grace, so the way the plugin treats the phase is tested over its port. The phase is "none", "active", "grace",
// "read_only" or "deleted".
func (c *Computer) ShowPhase(t *testing.T, phase string) {
	t.Helper()
	now := c.Clock.Now()
	subscription := domain.State{
		Phase: domain.PhaseNone, PeriodEnd: time.Time{}, WritesEnd: time.Time{}, DeleteAt: time.Time{},
		PlanID: "", QuotaBytes: 0, UsedBytes: 0, IsCanceled: false, Role: domain.RoleNone, Actions: nil,
	}
	ended := func(phase domain.Phase, ago time.Duration) domain.State {
		end := now.Add(-ago)
		return domain.State{
			Phase: phase, PeriodEnd: end, WritesEnd: end.Add(7 * day), DeleteAt: end.Add(60 * day), PlanID: DefaultPlan, QuotaBytes: 10 << 30, UsedBytes: 0,
			IsCanceled: false, Role: domain.RoleNone, Actions: nil,
		}
	}
	switch phase {
	case "none":
	case "active":
		subscription = ended(domain.PhaseActive, -subscribePeriod)
	case "grace":
		subscription = ended(domain.PhaseGrace, day)
	case "read_only":
		subscription = ended(domain.PhaseReadOnly, 8*day)
	case "deleted":
		subscription = ended(domain.PhaseDeleted, 61*day)
	default:
		t.Fatalf("unknown phase %q", phase)
	}
	c.subscriptions = phaseSource{Subscriptions: cloud.NewSubscriptionAccess(c.Cloud), subscription: subscription}
}

// ShowSubscription makes the plugin of this computer read the subscription from the source.
func (c *Computer) ShowSubscription(source ports.Subscriptions) { c.subscriptions = source }
