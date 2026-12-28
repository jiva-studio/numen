package syncvault

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

func (f *passFixture) addChangedNote() {
	f.scan.Changes = []transfer.Change{{Path: "Milk.md", Size: 4}}
	f.addSmallFile("Milk.md", []byte("milk"))
}

func committedMilk() []ports.CommitOutcome {
	return []ports.CommitOutcome{{
		Path: "Milk.md", Status: transfer.Committed, Record: transfer.FileRecord{FileID: []byte{1}, Path: "Milk.md", BaseHash: note.Hash([]byte("milk"))},
	}}
}

func pendingKey(int) (ports.VaultKeyState, error) {
	return ports.VaultKeyState{IsChanged: false, IsPending: true}, nil
}

func TestPassRunPausesTheChangesWhileTheVaultKeyRotationIsPending(t *testing.T) {
	f := newPassFixture(t)
	f.addChangedNote()
	f.vaultKey.Answer = pendingKey

	if err := f.use.run(t.Context(), f.p); err != nil {
		t.Fatalf("run() err = %v, want nil while the key rotates", err)
	}
	if len(f.commit.Calls()) != 0 {
		t.Errorf("commits = %d, want none while the key rotates", len(f.commit.Calls()))
	}
	if len(f.progress.Statuses) != 1 || !f.progress.Statuses[0].IsKeyPending || !f.progress.Statuses[0].LastSyncedAt.IsZero() {
		t.Fatalf("statuses = %+v, want one with the key pending and the earlier time of the last sync", f.progress.Statuses)
	}
	if len(f.health.Reported) != 0 {
		t.Errorf("warnings = %+v, want none while the key rotates", f.health.Reported)
	}
}

func TestPassRunSendsTheChangesOnceTheVaultKeyIsCurrent(t *testing.T) {
	f := newPassFixture(t)
	f.addChangedNote()
	f.commit.Outcomes = committedMilk()

	if err := f.use.run(t.Context(), f.p); err != nil {
		t.Fatalf("run() err = %v, want nil", err)
	}
	if len(f.commit.Calls()) != 1 {
		t.Fatalf("commits = %d, want 1", len(f.commit.Calls()))
	}
	if len(f.vaultKey.Fresh) != 1 {
		t.Errorf("key reads = %d, want 1 before the push", len(f.vaultKey.Fresh))
	}
	if status := f.progress.Statuses[len(f.progress.Statuses)-1]; status.IsKeyPending || !status.LastSyncedAt.Equal(f.clock.Time) {
		t.Errorf("status = %+v, want the key current and the time of this pass", status)
	}
}

func TestPassRunRotatesAndSendsAgainWhenTheServerRefusesAnOldEpoch(t *testing.T) {
	f := newPassFixture(t)
	f.addChangedNote()
	f.commit.Answer = func(call int, _ ports.CommitInput) ([]ports.CommitOutcome, error) {
		if call == 1 {
			return nil, transfer.ErrInvalidRevision
		}
		return committedMilk(), nil
	}
	f.vaultKey.Answer = func(call int) (ports.VaultKeyState, error) {
		return ports.VaultKeyState{IsChanged: call == 2, IsPending: false}, nil
	}

	if err := f.use.run(t.Context(), f.p); err != nil {
		t.Fatalf("run() err = %v, want nil after the retry", err)
	}
	if len(f.commit.Calls()) != 2 {
		t.Fatalf("commits = %d, want the refused one and the retry", len(f.commit.Calls()))
	}
	if len(f.vaultKey.Fresh) != 2 || f.vaultKey.Fresh[0] || !f.vaultKey.Fresh[1] {
		t.Errorf("fresh reads of the key reads = %v, want the read after the refusal to ask the server", f.vaultKey.Fresh)
	}
	if len(f.health.Reported) != 0 {
		t.Errorf("warnings = %+v, want none", f.health.Reported)
	}
}

func TestPassRunPausesTheChangesWhenTheServerRejectsAnOldEpochBeforeTheNewKey(t *testing.T) {
	f := newPassFixture(t)
	f.addChangedNote()
	f.commit.Err = transfer.ErrInvalidRevision
	f.vaultKey.Answer = func(call int) (ports.VaultKeyState, error) {
		return ports.VaultKeyState{IsChanged: false, IsPending: call == 2}, nil
	}

	if err := f.use.run(t.Context(), f.p); err != nil {
		t.Fatalf("run() err = %v, want nil while the key rotates", err)
	}
	if len(f.commit.Calls()) != 1 {
		t.Errorf("commits = %d, want only the refused one", len(f.commit.Calls()))
	}
	if len(f.progress.Statuses) != 1 || !f.progress.Statuses[0].IsKeyPending {
		t.Fatalf("statuses = %+v, want one with the key pending", f.progress.Statuses)
	}
	if len(f.health.Reported) != 0 {
		t.Errorf("warnings = %+v, want none while the key rotates", f.health.Reported)
	}
}

func TestPassRunReturnsTheInvalidRevisionErrorWhenTheVaultKeyIsCurrent(t *testing.T) {
	f := newPassFixture(t)
	f.addChangedNote()
	f.commit.Err = transfer.ErrInvalidRevision

	err := f.use.run(t.Context(), f.p)

	if !errors.Is(err, transfer.ErrInvalidRevision) {
		t.Fatalf("run() err = %v, want the refusal", err)
	}
	if len(f.commit.Calls()) != 1 {
		t.Errorf("commits = %d, want no retry with the same key", len(f.commit.Calls()))
	}
}

func TestPassRunReturnsTheErrorOfTheKeyRead(t *testing.T) {
	f := newPassFixture(t)
	f.addChangedNote()
	failure := errors.New("catalog unreadable")
	f.vaultKey.Answer = func(int) (ports.VaultKeyState, error) { return ports.VaultKeyState{}, failure }

	if err := f.use.run(t.Context(), f.p); !errors.Is(err, failure) {
		t.Fatalf("run() err = %v, want the failure of the key read", err)
	}
	if len(f.commit.Calls()) != 0 {
		t.Errorf("commits = %d, want none", len(f.commit.Calls()))
	}
}
