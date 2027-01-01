package history_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	historyusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/history"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

func (d device) getTrimDeps() historyusecase.TrimFilesDeps {
	return historyusecase.TrimFilesDeps{
		Lock: d.writeDeps.Lock, Files: d.writeDeps.Files, States: d.writeDeps.States,
		Entries: d.db.Vaults().HistoryFiles(), Clock: d.clock, Limits: d.limits, Report: d.writeDeps.Report,
	}
}

func (d device) trimHistory(t *testing.T, deps historyusecase.TrimFilesDeps) error {
	t.Helper()
	return historyusecase.NewTrimFiles(deps).Trim(t.Context(), d.vault)
}

func TestHistoryTrimChecksTheAgeLimitAndReportsTheVaultOnce(t *testing.T) {
	d := openDevice(t)
	d.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	d.flush(t)
	state, _ := d.currentFile(t)
	d.limits.Limits.Age = time.Hour
	d.clock.Set(state.LastTime.Add(time.Hour))
	deps := d.getTrimDeps()
	var reports []domain.VaultID
	deps.Report = func(id domain.VaultID) { reports = append(reports, id) }
	if err := d.trimHistory(t, deps); err != nil {
		t.Fatal(err)
	}
	if len(d.listFiles(t)) != 1 || len(reports) != 0 {
		t.Fatal("the file expired at the exact cutoff")
	}
	d.clock.Advance(time.Second)
	for range 2 {
		if err := d.trimHistory(t, deps); err != nil {
			t.Fatal(err)
		}
	}
	if len(d.listFiles(t)) != 0 || len(d.fileEntries(t, "Beds/Tomatoes.md")) != 0 {
		t.Error("the expired file or its entries survived")
	}
	if !slices.Equal(reports, []domain.VaultID{d.vault.ID}) {
		t.Errorf("reported vaults %v, want one report", reports)
	}
}

func TestHistoryTrimIgnoresMissingFilesWhenCountingBytes(t *testing.T) {
	d := openDevice(t)
	d.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	d.flush(t)
	state, _ := d.currentFile(t)
	d.limits.Limits.Size = state.Size
	missing := historydomain.FileState{Name: "history/missing.db", Size: state.Size, ModTime: state.ModTime, LastTime: state.LastTime.Add(time.Hour)}
	if err := d.writeDeps.States.SaveFile(t.Context(), d.vault.ID, missing); err != nil {
		t.Fatal(err)
	}
	deps := d.getTrimDeps()
	deps.Lock = historyusecase.NewFilesLock(unavailableHistoryLock{failure: errHistoryAccess})
	if err := d.trimHistory(t, deps); err != nil {
		t.Fatalf("the missing file caused a lock attempt: %v", err)
	}
	if len(d.listFiles(t)) != 1 || len(d.fileEntries(t, "Beds/Tomatoes.md")) != 1 {
		t.Error("trim removed the only file within the limit")
	}
}

func TestHistoryTrimReturnsListingErrorsBeforeAndAfterLocking(t *testing.T) {
	d := openDevice(t)
	d.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	d.flush(t)
	d.limits.Limits.Size = 1
	for _, pass := range []int{1, 2} {
		deps := d.getTrimDeps()
		deps.Files = &historyFiles{Files: deps.Files, listFailure: pass}
		if err := d.trimHistory(t, deps); !errors.Is(err, errHistoryAccess) {
			t.Errorf("file list on pass %d returned %v", pass, err)
		}
		deps = d.getTrimDeps()
		deps.States = &historyStates{FileStates: deps.States, listFailure: pass}
		if err := d.trimHistory(t, deps); !errors.Is(err, errHistoryAccess) {
			t.Errorf("state list on pass %d returned %v", pass, err)
		}
	}
	if len(d.listFiles(t)) != 1 || len(d.fileEntries(t, "Beds/Tomatoes.md")) != 1 {
		t.Error("trim removed history after a listing failure")
	}
}

func TestHistoryTrimWaitsForTheVaultAndReportsOtherLockFailures(t *testing.T) {
	d := openDevice(t)
	d.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	d.flush(t)
	d.limits.Limits.Size = 1
	deps := d.getTrimDeps()
	for _, reason := range []error{vault.ErrClaimed, edit.ErrNotExist} {
		deps.Lock = historyusecase.NewFilesLock(unavailableHistoryLock{failure: reason})
		if err := d.trimHistory(t, deps); err != nil {
			t.Errorf("temporarily unavailable vault %v returned %v", reason, err)
		}
	}
	deps.Lock = historyusecase.NewFilesLock(unavailableHistoryLock{failure: errHistoryAccess})
	if err := d.trimHistory(t, deps); !errors.Is(err, errHistoryAccess) {
		t.Errorf("trim returned %v, want the lock error", err)
	}
	if len(d.listFiles(t)) != 1 || len(d.fileEntries(t, "Beds/Tomatoes.md")) != 1 {
		t.Error("trim removed history without holding the lock")
	}
}

type historyLimitChange struct {
	change func()
}

func (l historyLimitChange) Claim(context.Context, domain.Vault, string) (func() error, error) {
	l.change()
	return func() error { return nil }, nil
}

func TestHistoryTrimChecksTheLimitAgainAfterLocking(t *testing.T) {
	d := openDevice(t)
	d.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	d.flush(t)
	state, _ := d.currentFile(t)
	d.limits.Limits.Size = 1
	deps := d.getTrimDeps()
	deps.Lock = historyusecase.NewFilesLock(historyLimitChange{change: func() {
		d.limits.Limits.Size = state.Size
	}})
	deps.Report = func(domain.VaultID) { t.Error("reported a removal after the limit changed") }
	if err := d.trimHistory(t, deps); err != nil {
		t.Fatal(err)
	}
	if len(d.listFiles(t)) != 1 || len(d.fileEntries(t, "Beds/Tomatoes.md")) != 1 {
		t.Error("trim removed history that fits the new limit")
	}
}

type failedEntryRemoval struct{}

func (failedEntryRemoval) RemoveFileEntries(context.Context, domain.VaultID, string) error {
	return errHistoryAccess
}

func TestHistoryTrimKeepsTheFileWhenRemovingItsEntriesFails(t *testing.T) {
	d := openDevice(t)
	d.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	d.flush(t)
	d.limits.Limits.Size = 1
	deps := d.getTrimDeps()
	deps.Entries = failedEntryRemoval{}
	deps.Report = func(domain.VaultID) { t.Error("reported a failed removal") }
	if err := d.trimHistory(t, deps); !errors.Is(err, errHistoryAccess) {
		t.Errorf("trim returned %v, want the entry error", err)
	}
	if len(d.listFiles(t)) != 1 || len(d.fileEntries(t, "Beds/Tomatoes.md")) != 1 {
		t.Error("trim removed the file after failing to remove its entries")
	}
}

func TestHistoryTrimDistinguishesAMissingFileFromADiskError(t *testing.T) {
	for _, reason := range []error{edit.ErrNotExist, errHistoryAccess} {
		d := openDevice(t)
		d.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
		d.flush(t)
		d.limits.Limits.Size = 1
		deps := d.getTrimDeps()
		deps.Files = &historyFiles{Files: deps.Files, removeError: reason}
		var reports []domain.VaultID
		deps.Report = func(id domain.VaultID) { reports = append(reports, id) }
		err := d.trimHistory(t, deps)
		if errors.Is(reason, edit.ErrNotExist) {
			if err != nil || !slices.Equal(reports, []domain.VaultID{d.vault.ID}) {
				t.Errorf("missing file returned %v and reported %v", err, reports)
			}
		} else if !errors.Is(err, reason) || len(reports) != 0 {
			t.Errorf("disk error returned %v and reported %v", err, reports)
		}
		if len(d.fileEntries(t, "Beds/Tomatoes.md")) != 0 {
			t.Error("the entries survived the removal attempt")
		}
	}
}
