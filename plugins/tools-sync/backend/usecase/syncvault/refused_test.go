package syncvault_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
)

const (
	keyRefused   = "writes-refused"
	refusedHead  = "Your changes cannot be sent: "
	refusedTail  = ". They stay on this device."
	reasonCode   = "abuse_review"
	supportEmail = "support@jiva.studio"
)

func getKeys(c *synctest.Computer) []string {
	var keys []string
	for _, item := range c.Health.List() {
		keys = append(keys, item.Key)
	}
	return keys
}

func isRefused(c *synctest.Computer) func() bool {
	return func() bool { return c.HasItemKey(keyRefused) }
}

func startRefusedRun(t *testing.T, p *pair, changed <-chan domain.VaultID) {
	t.Helper()
	p.a.RestrictWrites(reasonCode)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	startRun(t, p.a, changed)
	synctest.WaitUntil(t, "the item of the refused writes", isRefused(p.a))
	if waited := p.a.Clock.AwaitWait(t); waited != interval {
		t.Fatalf("wait after the refused round = %v, want the interval of %v", waited, interval)
	}
}

func TestRunSync_RaisesOneRefusalItemWhenTheAccountIsRestricted(t *testing.T) {
	p := newPair(t)

	startRefusedRun(t, p, nil)

	item, _ := findItem(p.a, keyRefused)
	if !strings.HasPrefix(item.Text, refusedHead) || !strings.HasSuffix(item.Text, refusedTail) {
		t.Errorf("text = %q, want %q, the reason and %q", item.Text, refusedHead, refusedTail)
	}
	if !strings.Contains(item.Detail, reasonCode) || !strings.Contains(item.Detail, supportEmail) {
		t.Errorf("detail = %q, want the reason code %s and %s", item.Detail, reasonCode, supportEmail)
	}
	if keys := getKeys(p.a); !slices.Equal(keys, []string{keyRefused}) {
		t.Errorf("health items = %+v, want only %s", p.a.Health.List(), keyRefused)
	}
	if hasHeadOf(t, p.a, "milk")() {
		t.Error("the note is on the server, want it refused")
	}
}

func TestRunSync_ShowsOnlyTheSubscriptionItemWhenTheServerDoesNotAllowWrites(t *testing.T) {
	p := newPair(t)
	p.a.ShowPhase(t, "read_only")
	p.a.RefuseWrites()
	p.a.WriteNote(source, "Shopping list.md", "milk")

	startRun(t, p.a, nil)
	p.a.Clock.AwaitWait(t)

	if p.a.CountRefusedWrites() == 0 {
		t.Fatal("the pass sent no write, want one refused")
	}
	if keys := getKeys(p.a); !slices.Equal(keys, []string{keyNeeded}) {
		t.Errorf("health items = %+v, want only %s", p.a.Health.List(), keyNeeded)
	}
}

func TestRunSync_ASuccessfulPassOfAnotherVaultLeavesTheRefusalItem(t *testing.T) {
	p := newPair(t)
	p.a.AddVault(t, "Second")
	p.a.Connect(t, "Second")
	changed := make(chan domain.VaultID, 1)
	startRefusedRun(t, p, changed)

	changed <- "Second"
	p.a.Clock.AwaitWait(t)

	if !p.a.HasItemKey(keyRefused) {
		t.Errorf("health items = %+v, want %s kept after the pass over the other vault", p.a.Health.List(), keyRefused)
	}
}

// advanceUntil runs the rounds of the loop until the condition holds, at most rounds of them.
func advanceUntil(t *testing.T, c *synctest.Computer, waited time.Duration, rounds int, condition func() bool) {
	t.Helper()
	for range rounds {
		if condition() {
			return
		}
		c.Clock.Advance(waited)
		waited = c.Clock.AwaitWait(t)
	}
	if !condition() {
		t.Fatalf("the condition does not hold after %d rounds", rounds)
	}
}

func TestRunSync_ClearsTheRefusalItemWhenAWriteIsAccepted(t *testing.T) {
	p := newPair(t)
	startRefusedRun(t, p, nil)

	p.a.AllowWrites()

	advanceUntil(t, p.a, interval, 4, hasHeadOf(t, p.a, "milk"))
	synctest.WaitUntil(t, "the item cleared", func() bool { return !p.a.HasItemKey(keyRefused) })
}

func TestRunSync_ClearsTheRefusalItemWhenNothingIsLeftToSend(t *testing.T) {
	p := newPair(t)
	startRefusedRun(t, p, nil)

	p.a.Vaults.With(source).Remove("Shopping list.md")
	p.a.Clock.Advance(interval)
	p.a.Clock.AwaitWait(t)

	synctest.WaitUntil(t, "the item cleared", func() bool { return !p.a.HasItemKey(keyRefused) })
}

func TestRunSync_ReceivesNotesOnTheNormalScheduleWhileWritesAreRefused(t *testing.T) {
	p := newPair(t)
	startRefusedRun(t, p, nil)
	p.b.WriteNote(target, "Recipes.md", "soup")
	sync(t, p.b, target)

	p.a.Clock.Advance(interval)

	synctest.WaitUntil(t, "the note of the other computer", func() bool {
		text, isFound := p.a.ReadNote(source, "Recipes.md")
		return isFound && text == "soup"
	})
	if !p.a.HasItemKey(keyRefused) {
		t.Errorf("health items = %+v, want %s while the writes are refused", p.a.Health.List(), keyRefused)
	}
}

func TestRunSync_RetriesSendingWithBackoffWhileWritesAreRefused(t *testing.T) {
	p := newPair(t)
	startRefusedRun(t, p, nil)
	first := p.a.CountRefusedWrites()

	p.a.Clock.Advance(interval)
	p.a.Clock.AwaitWait(t)
	second := p.a.CountRefusedWrites()
	p.a.Clock.Advance(interval)
	p.a.Clock.AwaitWait(t)
	third := p.a.CountRefusedWrites()

	if first == 0 || second != first || third <= second {
		t.Errorf("refused writes after the rounds at 0, +%v and +%v = %d, %d and %d, want some, none more, then more", interval, 2*interval, first, second, third)
	}
}

func TestRunSync_KeepsTheOtherWarningsAndTheLastSyncTimeOfARefusedPass(t *testing.T) {
	p := newPair(t)
	clash := healthkey.Create("case-clash", string(source))
	p.b.WriteNote(target, "Papers/Report.md", "the report")
	sync(t, p.b, target)
	p.a.WriteNote(source, "Papers/report.md", "another report")
	sync(t, p.a, source)
	if !p.a.HasItemKey(clash) {
		t.Fatalf("health items = %+v, want the warning of the name that matches another name after the accepted pass", p.a.Health.List())
	}
	before, err := p.a.State.ReadStatus(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	p.a.Clock.Advance(time.Minute)

	startRefusedRun(t, p, nil)

	if !p.a.HasItemKey(clash) {
		t.Errorf("health items = %+v, want the warning of the name that matches another name next to %s", p.a.Health.List(), keyRefused)
	}
	after, err := p.a.State.ReadStatus(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	if !after.LastSyncedAt.Equal(before.LastSyncedAt) {
		t.Errorf("last sync = %v, want %v of the last pass whose changes were sent", after.LastSyncedAt, before.LastSyncedAt)
	}
}
