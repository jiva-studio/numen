package apply

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

func TestRetriesWaitAfterEachFailure(t *testing.T) {
	t.Parallel()
	retries := NewRetries(nil)
	vault, file := domain.VaultID("vault-1"), []byte("notes/plan.md")
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	for failure := 1; failure <= 65; failure++ {
		retries.Fail(vault, file, []byte("rev-1"), now)
		want := getExpectedRetryWait(failure)
		if got := retries.held[retryKey{vault: vault, file: string(file)}].until.Sub(now); got != want {
			t.Errorf("wait after failure %d = %v, want %v", failure, got, want)
		}
		if !retries.IsWaiting(vault, file, []byte("rev-1"), now.Add(want-time.Nanosecond)) {
			t.Errorf("after failure %d the file is not waiting just before %v", failure, want)
		}
		if retries.IsWaiting(vault, file, []byte("rev-1"), now.Add(want)) {
			t.Errorf("after failure %d the file is still waiting at %v", failure, want)
		}
	}
}

func getExpectedRetryWait(failure int) time.Duration {
	waits := []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 16 * time.Minute}
	if failure <= len(waits) {
		return waits[failure-1]
	}
	return 30 * time.Minute
}

func TestRetriesNewRevisionAfterManyFailures(t *testing.T) {
	t.Parallel()
	retries := NewRetries(nil)
	vault, file := domain.VaultID("vault-1"), []byte("notes/plan.md")
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	for range 65 {
		retries.Fail(vault, file, []byte("rev-1"), now)
	}
	if retries.IsWaiting(vault, file, []byte("rev-2"), now) {
		t.Fatal("a new revision waits after 65 failures of the old one")
	}
	retries.Fail(vault, file, []byte("rev-2"), now)
	if got := retries.held[retryKey{vault: vault, file: string(file)}].until.Sub(now); got != time.Minute {
		t.Errorf("wait after the first failure of a new revision = %v, want %v", got, time.Minute)
	}
}

func TestRetriesForgetEndsTheWait(t *testing.T) {
	t.Parallel()
	retries := NewRetries(nil)
	vault, file := domain.VaultID("vault-1"), []byte("notes/plan.md")
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	retries.Fail(vault, file, []byte("rev-1"), now)
	retries.Forget(vault, file)
	if retries.IsWaiting(vault, file, []byte("rev-1"), now) {
		t.Error("a forgotten file still waits")
	}
}

// timedWaker is the loop that keeps the times it was asked to pass over a vault at.
type timedWaker struct {
	at map[domain.VaultID][]time.Time
}

func (w *timedWaker) PassVaultAt(vault domain.VaultID, at time.Time) {
	w.at[vault] = append(w.at[vault], at)
}

func TestRetriesAskForAPassOverTheVaultAtTheEndOfEachWait(t *testing.T) {
	t.Parallel()
	loop := &timedWaker{at: map[domain.VaultID][]time.Time{}}
	retries := NewRetries(loop)
	vault, file := domain.VaultID("vault-1"), []byte("notes/plan.md")
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)

	retries.Fail(vault, file, []byte("rev-1"), now)
	retries.Fail(vault, file, []byte("rev-1"), now.Add(time.Minute))

	want := []time.Time{now.Add(time.Minute), now.Add(3 * time.Minute)}
	if got := loop.at[vault]; len(got) != 2 || !got[0].Equal(want[0]) || !got[1].Equal(want[1]) {
		t.Errorf("passes asked at %v, want %v", got, want)
	}
}

func TestRetriesAskAgainForAPassAtTheEndOfTheWaitOfAFileAPassSkips(t *testing.T) {
	t.Parallel()
	loop := &timedWaker{at: map[domain.VaultID][]time.Time{}}
	retries := NewRetries(loop)
	vault, file := domain.VaultID("vault-1"), []byte("notes/plan.md")
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	retries.Fail(vault, file, []byte("rev-1"), now)

	if !retries.IsWaiting(vault, file, []byte("rev-1"), now.Add(30*time.Second)) {
		t.Fatal("the file does not wait half a minute after its refusal")
	}

	if got := loop.at[vault]; len(got) != 2 || !got[1].Equal(now.Add(time.Minute)) {
		t.Errorf("passes asked at %v, want the end of the wait asked again", got)
	}
}
