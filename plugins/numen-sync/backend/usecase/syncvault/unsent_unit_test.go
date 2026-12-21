package syncvault

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

func TestHasUnsentTellsAVaultWithAChangeAndSendsNothing(t *testing.T) {
	f := newPassFixture(t)
	f.addSmallFile("Groceries.md", []byte("milk"))

	isEmptyUnsent, emptyErr := NewUnsent(f.use).HasUnsent(t.Context(), "vault-1")
	f.scan.Changes = []transfer.Change{{Path: "Groceries.md", Hash: "milk", Size: 4}}
	isChangedUnsent, changedErr := NewUnsent(f.use).HasUnsent(t.Context(), "vault-1")

	if emptyErr != nil || changedErr != nil {
		t.Fatalf("HasUnsent failed: %v, %v", emptyErr, changedErr)
	}
	if isEmptyUnsent || !isChangedUnsent {
		t.Errorf("unsent = %v without a change and %v with one, want false and true", isEmptyUnsent, isChangedUnsent)
	}
	if got := len(f.commit.Calls()) + len(f.pull.Calls); got != 0 {
		t.Errorf("the server was called %d times, want none", got)
	}
}

func TestHasUnsentTellsAFileTheStorageRejected(t *testing.T) {
	f := newPassFixture(t)
	f.commit.Answer = rejectScans
	f.addSmallFile("Scan.pdf", []byte("%PDF-1.7"))
	f.scan.Changes = []transfer.Change{{Path: "Scan.pdf", Hash: "scan-v1", Size: 8}}
	f.runAgain(t)

	isUnsent, err := NewUnsent(f.use).HasUnsent(t.Context(), "vault-1")

	if err != nil {
		t.Fatal(err)
	}
	if !isUnsent {
		t.Error("a file the storage rejected is not told as unsent")
	}
}

func TestHasUnsentRefusesAFileThatCannotBeRead(t *testing.T) {
	f := newPassFixture(t)
	f.scan.Err = transfer.ErrUnreadable

	_, err := NewUnsent(f.use).HasUnsent(t.Context(), "vault-1")

	if !errors.Is(err, transfer.ErrUnreadable) {
		t.Errorf("error = %v, want ErrUnreadable", err)
	}
	if len(f.scan.Inputs) != 1 || !f.scan.Inputs[0].IsUnreadableRefused {
		t.Errorf("scans = %+v, want one that refuses a file it cannot read", f.scan.Inputs)
	}
}
