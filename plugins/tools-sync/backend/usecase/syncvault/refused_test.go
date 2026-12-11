package syncvault_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault"
)

const (
	keyRefused   = "writes-refused"
	refusedHead  = "Your changes cannot be sent: "
	refusedTail  = ". They stay on this device."
	reasonCode   = "abuse_review"
	supportEmail = "support@numen.md"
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

func startRefusedRun(t *testing.T, p *pair, wakes syncvault.Wakes) {
	t.Helper()
	p.a.GetWrites().Restrict(reasonCode)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	startRun(t, p.a, wakes)
	synctest.WaitUntil(t, "the item of the refused writes", isRefused(p.a))
	if waited := p.a.Clock.AwaitWait(t); waited != interval {
		t.Fatalf("wait after the refused round = %v, want the interval of %v", waited, interval)
	}
}

func TestRunSync_RaisesTheWritesRefusedItemWhenTheAccountIsRestricted(t *testing.T) {
	p := newPair(t)

	startRefusedRun(t, p, p.a.NewWakes())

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
	p.a.GetWrites().Refuse()
	p.a.WriteNote(source, "Shopping list.md", "milk")

	startRun(t, p.a, p.a.NewWakes())
	p.a.Clock.AwaitWait(t)

	if p.a.GetWrites().CountRefused() == 0 {
		t.Fatal("the pass sent no write, want one refused")
	}
	if keys := getKeys(p.a); !slices.Equal(keys, []string{keyNeeded}) {
		t.Errorf("health items = %+v, want only %s", p.a.Health.List(), keyNeeded)
	}
}

func TestRunSync_ASuccessfulPassOfAnotherVaultDoesNotClearTheWritesRefusedItem(t *testing.T) {
	p := newPair(t)
	p.a.AddVault(t, "Second")
	p.a.Connect(t, "Second")
	wakes := p.a.NewWakes()
	startRefusedRun(t, p, wakes)

	wakes.PassVault("Second")
	p.a.Clock.AwaitWait(t)

	if !p.a.HasItemKey(keyRefused) {
		t.Errorf("health items = %+v, want %s kept after the pass over the other vault", p.a.Health.List(), keyRefused)
	}
}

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

func TestRunSync_ClearsTheWritesRefusedItemWhenAWriteIsAccepted(t *testing.T) {
	p := newPair(t)
	startRefusedRun(t, p, p.a.NewWakes())

	p.a.GetWrites().Allow()

	advanceUntil(t, p.a, interval, 4, hasHeadOf(t, p.a, "milk"))
	synctest.WaitUntil(t, "the item cleared", func() bool { return !p.a.HasItemKey(keyRefused) })
}

func TestRunSync_ClearsTheWritesRefusedItemWhenNoChangeIsUnsent(t *testing.T) {
	p := newPair(t)
	startRefusedRun(t, p, p.a.NewWakes())

	p.a.Vaults.With(source).Remove("Shopping list.md")
	p.a.Clock.Advance(interval)
	p.a.Clock.AwaitWait(t)

	synctest.WaitUntil(t, "the item cleared", func() bool { return !p.a.HasItemKey(keyRefused) })
}

func TestRunSync_ReceivesNotesOnTheNormalScheduleWhileWritesAreRefused(t *testing.T) {
	p := newPair(t)
	startRefusedRun(t, p, p.a.NewWakes())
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
	startRefusedRun(t, p, p.a.NewWakes())
	first := p.a.GetWrites().CountRefused()

	p.a.Clock.Advance(interval)
	p.a.Clock.AwaitWait(t)
	second := p.a.GetWrites().CountRefused()
	p.a.Clock.Advance(interval)
	p.a.Clock.AwaitWait(t)
	third := p.a.GetWrites().CountRefused()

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

	startRefusedRun(t, p, p.a.NewWakes())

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

func startRefusedDiskRun(t *testing.T, p *pair) {
	t.Helper()
	p.b.GetWrites().Restrict(reasonCode)
	p.b.WriteNote(target, "Shopping list.md", "milk")
	startRun(t, p.b, p.b.NewWakes())
	advanceUntil(t, p.b, p.b.Clock.AwaitWait(t), 4, isRefused(p.b))
}

func writeNoteOfAgeAtNextRound(t *testing.T, c *synctest.Computer, path, text string, age time.Duration) {
	t.Helper()
	c.WriteNote(target, path, text)
	at := c.Clock.Now().Add(interval - age)
	if err := os.Chtimes(filepath.Join(c.Vaults.With(target).Vault().Path, path), at, at); err != nil {
		t.Fatal(err)
	}
}

func readLastSync(t *testing.T, c *synctest.Computer) time.Time {
	t.Helper()
	status, err := c.State.ReadStatus(t.Context(), target)
	if err != nil {
		t.Fatal(err)
	}
	return status.LastSyncedAt
}

func TestRunSync_KeepsTheWritesRefusedItemWhileAnEditIsYoungerThanTenSeconds(t *testing.T) {
	p := newDiskPair(t)
	startRefusedDiskRun(t, p)
	before := readLastSync(t, p.b)
	p.b.Vaults.With(target).Remove("Shopping list.md")
	writeNoteOfAgeAtNextRound(t, p.b, "Recipes.md", "soup", 3*time.Second)

	p.b.Clock.Advance(interval)
	p.b.Clock.AwaitWait(t)

	if !p.b.HasItemKey(keyRefused) {
		t.Errorf("health items = %+v, want %s while the new note is unsent", p.b.Health.List(), keyRefused)
	}
	if after := readLastSync(t, p.b); !after.Equal(before) {
		t.Errorf("last sync = %v, want %v of the last pass whose changes were sent", after, before)
	}
}

func TestRunSync_KeepsTheBackoffOfRefusedWritesWhileAnEditIsYoungerThanTenSeconds(t *testing.T) {
	p := newDiskPair(t)
	startRefusedDiskRun(t, p)
	p.b.Vaults.With(target).Remove("Shopping list.md")
	writeNoteOfAgeAtNextRound(t, p.b, "Recipes.md", "soup", 3*time.Second)
	p.b.Clock.Advance(interval)
	p.b.Clock.AwaitWait(t)

	p.b.Clock.Advance(interval)
	p.b.Clock.AwaitWait(t)
	second := p.b.GetWrites().CountRefused()
	p.b.Clock.Advance(interval)
	p.b.Clock.AwaitWait(t)
	p.b.Clock.Advance(interval)
	p.b.Clock.AwaitWait(t)

	if third := p.b.GetWrites().CountRefused(); third != second {
		t.Errorf("refused writes after the rounds at +%v and +%v = %d and %d, want none more before the doubled backoff ends", 2*interval, 4*interval, second, third)
	}
}

func TestRunSync_ClearsTheWritesRefusedItemWhenNothingIsLeftToSend(t *testing.T) {
	p := newDiskPair(t)
	startRefusedDiskRun(t, p)
	p.b.Vaults.With(target).Remove("Shopping list.md")

	p.b.Clock.Advance(interval)
	p.b.Clock.AwaitWait(t)

	if p.b.HasItemKey(keyRefused) {
		t.Errorf("health items = %+v, want no %s when nothing is left to send", p.b.Health.List(), keyRefused)
	}
	if after, now := readLastSync(t, p.b), p.b.Clock.Now(); !after.Equal(now) {
		t.Errorf("last sync = %v, want %v of the round that had nothing to send", after, now)
	}
}

func TestRunSync_KeepsTheWritesRefusedItemWhileARemovalIsWaiting(t *testing.T) {
	p := newPair(t)
	p.a.WriteNote(source, "Recipes.md", "soup")
	sync(t, p.a, source)
	startRefusedRun(t, p, p.a.NewWakes())
	before, err := p.a.State.ReadStatus(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	p.a.Vaults.With(source).Remove("Shopping list.md")
	p.a.Vaults.With(source).Remove("Recipes.md")

	p.a.Clock.Advance(interval)
	p.a.Clock.AwaitWait(t)

	if !p.a.HasItemKey(keyRefused) {
		t.Errorf("health items = %+v, want %s while the removal is waiting", p.a.Health.List(), keyRefused)
	}
	after, err := p.a.State.ReadStatus(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	if !after.LastSyncedAt.Equal(before.LastSyncedAt) {
		t.Errorf("last sync = %v, want %v of the last pass whose changes were sent", after.LastSyncedAt, before.LastSyncedAt)
	}
}

func TestRunSync_KeepsTheBackoffOfRefusedWritesWhileARemovalIsWaiting(t *testing.T) {
	p := newPair(t)
	p.a.WriteNote(source, "Recipes.md", "soup")
	sync(t, p.a, source)
	startRefusedRun(t, p, p.a.NewWakes())
	first := p.a.GetWrites().CountRefused()
	p.a.Vaults.With(source).Remove("Shopping list.md")
	p.a.Vaults.With(source).Remove("Recipes.md")
	p.a.Clock.Advance(interval)
	p.a.Clock.AwaitWait(t)

	p.a.Clock.Advance(interval)
	p.a.Clock.AwaitWait(t)
	second := p.a.GetWrites().CountRefused()
	p.a.Clock.Advance(interval)
	p.a.Clock.AwaitWait(t)
	p.a.Clock.Advance(interval)
	p.a.Clock.AwaitWait(t)

	if second <= first {
		t.Fatalf("refused writes after the retry at +%v = %d, want more than %d", 2*interval, second, first)
	}
	if third := p.a.GetWrites().CountRefused(); third != second {
		t.Errorf("refused writes after the rounds at +%v and +%v = %d and %d, want none more before the doubled backoff ends", 2*interval, 4*interval, second, third)
	}
}
