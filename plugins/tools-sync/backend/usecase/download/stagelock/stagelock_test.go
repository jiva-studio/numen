package stagelock

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

const (
	unitVault      domain.VaultID = "vault-a"
	unitOtherVault domain.VaultID = "vault-b"
)

func TestHold_TracksReferenceCountAndReleasesCleanly(t *testing.T) {
	l := NewLocks()
	if l.IsHeld(unitVault, "a.part") {
		t.Fatal("expected unheld file to report false")
	}

	release1 := l.Hold(unitVault, "a.part")
	release2 := l.Hold(unitVault, "a.part")
	releaseOther := l.Hold(unitOtherVault, "a.part")

	if !l.IsHeld(unitVault, "a.part") {
		t.Fatal("expected held file to report true")
	}
	if l.IsHeld(unitVault, "b.part") {
		t.Fatal("expected different name to report false")
	}

	release1()
	if !l.IsHeld(unitVault, "a.part") {
		t.Fatal("expected file to remain held after one of two releases")
	}

	release2()
	if l.IsHeld(unitVault, "a.part") {
		t.Fatal("expected file to be unheld after all releases")
	}
	if _, exists := l.held[unitVault]["a.part"]; exists {
		t.Fatal("expected map entry to be deleted after count reaches zero")
	}
	if !l.IsHeld(unitOtherVault, "a.part") {
		t.Fatal("expected other vault hold to remain active")
	}

	// Extra release call leaves map clean so a subsequent hold succeeds.
	release2()
	release3 := l.Hold(unitVault, "a.part")
	if !l.IsHeld(unitVault, "a.part") {
		t.Fatal("expected subsequent hold after extra release to be active")
	}
	release3()
	releaseOther()
}

func TestLockEntries_ReusesVaultMutexAndSerializesAccess(t *testing.T) {
	l := NewLocks()

	unlock1 := l.LockEntries(unitVault)
	firstLock := l.vaults[unitVault]

	// Different vault acquires without blocking.
	unlockOther := l.LockEntries(unitOtherVault)
	otherLock := l.vaults[unitOtherVault]
	if firstLock == otherLock {
		t.Fatal("expected distinct mutexes for distinct vaults")
	}
	unlockOther()

	if firstLock.TryLock() {
		firstLock.Unlock()
		t.Fatal("vault mutex was not locked by LockEntries")
	}

	unlock1()

	if !firstLock.TryLock() {
		t.Fatal("vault mutex was not released by unlock")
	}
	firstLock.Unlock()

	unlock2 := l.LockEntries(unitVault)
	if l.vaults[unitVault] != firstLock {
		unlock2()
		t.Fatal("expected vault mutex to be reused across calls")
	}
	unlock2()
}
