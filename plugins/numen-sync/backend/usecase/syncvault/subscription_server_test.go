package syncvault_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	subscriptiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/subscription"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/round"
)

const (
	keyNeeded     = "subscription-needed"
	graceTextHead = "Subscription ended: changes are sent until "
)

func TestRunSync_WarnsThatChangesAreSentUntilTheEndOfTheGraceAndStillSendsTheNote(t *testing.T) {
	p := newGracePair(t)
	p.a.WriteNote(source, "Shopping list.md", "milk")

	startRun(t, p.a, p.a.NewWakes())

	writesEnd := p.a.Clock.Now().Add(6 * 24 * time.Hour).Format("2 Jan 2006")
	stacktest.WaitUntil(t, "the grace warning", func() bool { return p.a.HasItem(graceTextHead + writesEnd) })
	stacktest.WaitUntil(t, "the note on the server", hasHeadOf(t, p.a, "milk"))
	if !p.a.HasItemKey(keyNeeded) {
		t.Errorf("health items = %+v, want the warning under %s", p.a.Health.List(), keyNeeded)
	}
}

func TestRunSync_RaisesNoWarningForAnActiveSubscription(t *testing.T) {
	p := newPair(t)
	p.a.WriteNote(source, "Shopping list.md", "milk")

	startRun(t, p.a, p.a.NewWakes())

	stacktest.WaitUntil(t, "the note on the server", hasHeadOf(t, p.a, "milk"))
	p.a.Clock.AwaitWait(t)
	if p.a.HasItemKey(keyNeeded) {
		t.Errorf("health items = %+v, want no subscription warning", p.a.Health.List())
	}
}

func newGracePair(t *testing.T) *pair {
	t.Helper()
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	words := stacktest.NewWords(t)
	a := synctest.NewUnsubscribedComputer(t, server, clock, string(source), words)
	a.SetPhase(t, "grace")
	a.Connect(t, source)
	b := synctest.NewSecondComputer(t, server, clock, string(target), words, a)
	b.ConnectExisting(t, target, a.Link(t, source).RemoteVaultID)
	return &pair{server: server, a: a, b: b}
}

// changingSubscription is the subscription of the account, which a test ends and renews.
type changingSubscription struct{ phase atomic.Int32 }

func (s *changingSubscription) GetSubscription(context.Context) (subscriptiondomain.State, error) {
	return subscriptiondomain.State{Phase: subscriptiondomain.Phase(s.phase.Load())}, nil
}

func startEndedRun(t *testing.T, p *pair) *changingSubscription {
	t.Helper()
	ended := &changingSubscription{}
	ended.phase.Store(int32(subscriptiondomain.PhaseReadOnly))
	rounds := p.a.RoundDeps()
	rounds.Warn = subscription.NewWarn(subscription.WarnDeps{Subscriptions: ended, Health: rounds.Health, AccountPluginID: accountprotocol.AccountPluginID})
	deps := p.a.RunDeps(interval, p.a.NewWakes())
	deps.Round = round.NewRound(rounds)
	startRunOver(t, deps)
	p.a.Clock.AwaitWait(t)
	if !p.a.HasItemKey(keyNeeded) {
		t.Fatalf("health items = %+v, want %s once the subscription ended", p.a.Health.List(), keyNeeded)
	}
	return ended
}

func TestRunSync_ClearsTheWarningOnceTheSubscriptionIsRenewed(t *testing.T) {
	for _, one := range []struct {
		name        string
		isConnected bool
	}{
		{name: "with a connected vault", isConnected: true},
		{name: "after the last vault was disconnected"},
	} {
		t.Run(one.name, func(t *testing.T) {
			p := newPair(t)
			account := startEndedRun(t, p)
			if !one.isConnected {
				if err := p.a.State.ForgetVault(t.Context(), source); err != nil {
					t.Fatal(err)
				}
				p.a.Clock.Advance(interval)
				p.a.Clock.AwaitWait(t)
				if !p.a.HasItemKey(keyNeeded) {
					t.Fatalf("health items = %+v, want %s until the renewal", p.a.Health.List(), keyNeeded)
				}
			}

			account.phase.Store(int32(subscriptiondomain.PhaseActive))
			p.a.Clock.Advance(interval)
			p.a.Clock.AwaitWait(t)

			if p.a.HasItemKey(keyNeeded) {
				t.Errorf("health items = %+v, want no %s after the renewal", p.a.Health.List(), keyNeeded)
			}
		})
	}
}
