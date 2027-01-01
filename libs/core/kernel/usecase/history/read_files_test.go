package history_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	historyusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/history"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

var errHistoryAccess = errors.New("history access failed")

type historyFiles struct {
	historyusecase.Files
	listFailure int
	lists       int
	opened      []string
	openError   error
	removeError error
}

func (f *historyFiles) List(ctx context.Context, v domain.Vault, folder string) ([]domain.FileStat, error) {
	f.lists++
	if f.lists == f.listFailure {
		return nil, errHistoryAccess
	}
	return f.Files.List(ctx, v, folder)
}

func (f *historyFiles) Open(ctx context.Context, v domain.Vault, name string) (io.ReadSeekCloser, error) {
	f.opened = append(f.opened, name)
	if f.openError != nil {
		return nil, f.openError
	}
	return f.Files.Open(ctx, v, name)
}

func (f *historyFiles) Remove(ctx context.Context, v domain.Vault, name string) error {
	if f.removeError != nil {
		return f.removeError
	}
	return f.Files.Remove(ctx, v, name)
}

type historyStates struct {
	historyusecase.FileStates
	listFailure int
	lists       int
	forgetError error
}

func (s *historyStates) ListFiles(ctx context.Context, id domain.VaultID) ([]historydomain.FileState, error) {
	s.lists++
	if s.lists == s.listFailure {
		return nil, errHistoryAccess
	}
	return s.FileStates.ListFiles(ctx, id)
}

func (s *historyStates) ForgetFile(ctx context.Context, id domain.VaultID, name string) error {
	if s.forgetError != nil {
		return s.forgetError
	}
	return s.FileStates.ForgetFile(ctx, id, name)
}

func (d device) getReadDeps() historyusecase.ReadFilesDeps {
	return historyusecase.ReadFilesDeps{
		Lock: d.writeDeps.Lock, Files: d.writeDeps.Files, Format: d.writeDeps.Format,
		States: d.writeDeps.States, Entries: d.db.Vaults().HistoryFiles(),
		Contents: d.objects, Clock: d.clock, Limits: d.limits,
	}
}

func (d device) getHistoryStates(t *testing.T) []historydomain.FileState {
	t.Helper()
	states, err := d.writeDeps.States.ListFiles(t.Context(), d.vault.ID)
	if err != nil {
		t.Fatal(err)
	}
	return states
}

func (d device) readHistory(t *testing.T, deps historyusecase.ReadFilesDeps) error {
	t.Helper()
	return historyusecase.NewReadFiles(deps).Execute(t.Context(), d.vault, func(err error) {
		*d.skipped = append(*d.skipped, err)
	})
}

func TestHistoryReadSkipsTheLockOnlyForAnEmptyVault(t *testing.T) {
	d := openDevice(t)
	deps := d.getReadDeps()
	deps.Lock = historyusecase.NewFilesLock(unavailableHistoryLock{failure: errHistoryAccess})
	if err := d.readHistory(t, deps); err != nil {
		t.Fatalf("empty vault requested a lock: %v", err)
	}
	d.put(t, "new.db", []byte("broken"))
	if err := d.readHistory(t, deps); !errors.Is(err, errHistoryAccess) {
		t.Errorf("new file returned %v, want the lock error", err)
	}
	for _, reason := range []error{vault.ErrClaimed, edit.ErrNotExist} {
		deps.Lock = historyusecase.NewFilesLock(unavailableHistoryLock{failure: reason})
		if err := d.readHistory(t, deps); err != nil {
			t.Errorf("temporarily unavailable vault %v returned %v", reason, err)
		}
	}
	if len(*d.skipped) != 0 || len(d.getHistoryStates(t)) != 0 {
		t.Error("read a file without holding the lock")
	}
}

func TestHistoryReadReturnsListingErrorsBeforeAndAfterLocking(t *testing.T) {
	d := openDevice(t)
	d.put(t, "new.db", []byte("broken"))
	for _, pass := range []int{1, 2} {
		deps := d.getReadDeps()
		deps.Files = &historyFiles{Files: deps.Files, listFailure: pass}
		if err := d.readHistory(t, deps); !errors.Is(err, errHistoryAccess) {
			t.Errorf("file list on pass %d returned %v", pass, err)
		}
		deps = d.getReadDeps()
		deps.States = &historyStates{FileStates: deps.States, listFailure: pass}
		if err := d.readHistory(t, deps); !errors.Is(err, errHistoryAccess) {
			t.Errorf("state list on pass %d returned %v", pass, err)
		}
	}
	if len(*d.skipped) != 0 || len(d.getHistoryStates(t)) != 0 {
		t.Error("processed files after a failed listing")
	}
}

func TestHistoryReadForgetsEveryMissingStateAndKeepsTheEntries(t *testing.T) {
	d := openDevice(t)
	d.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	d.flush(t)
	current, _ := d.currentFile(t)
	for _, name := range []string{"history/first.db", "history/second.db"} {
		if err := d.writeDeps.States.SaveFile(t.Context(), d.vault.ID, historydomain.FileState{Name: name, ModTime: d.clock.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	d.receive(t.Context(), t)
	if states := d.getHistoryStates(t); !slices.Equal(states, []historydomain.FileState{current}) {
		t.Errorf("states after removing missing files: %+v", states)
	}
	if err := os.Remove(filepath.Join(d.vault.Path, ".numen", current.Name)); err != nil {
		t.Fatal(err)
	}
	deps := d.getReadDeps()
	deps.States = &historyStates{FileStates: deps.States, forgetError: errHistoryAccess}
	if err := d.readHistory(t, deps); !errors.Is(err, errHistoryAccess) {
		t.Errorf("forgetting the last state returned %v", err)
	}
	d.receive(t.Context(), t)
	if len(d.getHistoryStates(t)) != 0 || len(d.fileEntries(t, "Beds/Tomatoes.md")) != 1 {
		t.Error("the removed file kept its state or lost its entry")
	}
}

func TestHistoryReadUsesSizeAndModificationTimeToSkipKnownFiles(t *testing.T) {
	d := openDevice(t)
	d.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	d.flush(t)
	state, _ := d.currentFile(t)
	files := &historyFiles{Files: d.writeDeps.Files}
	deps := d.getReadDeps()
	deps.Files = files
	if err := d.readHistory(t, deps); err != nil || len(files.opened) != 0 {
		t.Fatalf("unchanged file opened %v, error %v", files.opened, err)
	}
	for _, changed := range []historydomain.FileState{
		{Name: state.Name, Size: state.Size + 1, ModTime: state.ModTime},
		{Name: state.Name, Size: state.Size, ModTime: state.ModTime.Add(-time.Hour)},
	} {
		if err := deps.States.SaveFile(t.Context(), d.vault.ID, changed); err != nil {
			t.Fatal(err)
		}
		if err := d.readHistory(t, deps); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(files.opened, []string{state.Name, state.Name}) {
		t.Errorf("opened %v, want a read after each change", files.opened)
	}
}

func TestHistoryReadHandlesAFileDisappearingAfterListing(t *testing.T) {
	d := openDevice(t)
	d.put(t, "new.db", []byte("broken"))
	files := &historyFiles{Files: d.writeDeps.Files, openError: edit.ErrNotExist}
	deps := d.getReadDeps()
	deps.Files = files
	if err := d.readHistory(t, deps); err != nil {
		t.Fatal(err)
	}
	if len(*d.skipped) != 0 || len(d.getHistoryStates(t)) != 0 {
		t.Error("the missing file was reported or recorded")
	}
	files.openError = errHistoryAccess
	if err := d.readHistory(t, deps); !errors.Is(err, errHistoryAccess) {
		t.Errorf("opening a file returned %v", err)
	}
}

func TestHistoryReadReportsDamagedFilesOncePerVersion(t *testing.T) {
	d := openDevice(t)
	d.put(t, "damaged.db", []byte("broken"))
	d.receive(t.Context(), t)
	d.receive(t.Context(), t)
	d.put(t, "damaged.db", []byte("still broken"))
	d.receive(t.Context(), t)
	if len(*d.skipped) != 2 {
		t.Fatalf("damage reports %v, want one per version", *d.skipped)
	}
	for _, err := range *d.skipped {
		if !errors.Is(err, historydomain.ErrDamagedFile) {
			t.Errorf("the report lost the damage error: %v", err)
		}
	}
}

func TestHistoryReadKeepsEntriesAtTheAgeLimit(t *testing.T) {
	phone, laptop := openDevice(t), openDevice(t)
	phone.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	phone.clock.Advance(time.Hour)
	phone.write(t.Context(), t, "Beds/Peppers.md", "Water at night.\n")
	phone.flush(t)
	phone.sendTo(t, laptop)
	laptop.clock.Set(phone.clock.Now().Add(time.Hour))
	laptop.limits.Limits.Age = time.Hour
	laptop.receive(t.Context(), t)
	if len(laptop.fileEntries(t, "Beds/Tomatoes.md")) != 0 || len(laptop.fileEntries(t, "Beds/Peppers.md")) != 1 {
		t.Fatal("the reader must keep only the entry at the cutoff")
	}
	if states := laptop.getHistoryStates(t); len(states) != 1 || !states[0].LastTime.Equal(phone.clock.Now()) {
		t.Errorf("recorded file states %+v", states)
	}
}

type failedEntryLookup struct {
	historyusecase.EntryAdder
}

func (failedEntryLookup) ListUnknown(context.Context, domain.VaultID, []historydomain.SharedEntry) ([]historydomain.SharedEntry, error) {
	return nil, errHistoryAccess
}

type failedContentStore struct {
	historyusecase.ContentKeeper
}

func (failedContentStore) PutContent(context.Context, []byte) (string, error) {
	return "", errHistoryAccess
}

func TestHistoryReadRetriesAfterAStorageFailure(t *testing.T) {
	phone, laptop := openDevice(t), openDevice(t)
	phone.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	phone.flush(t)
	phone.sendTo(t, laptop)
	deps := laptop.getReadDeps()
	deps.Entries = failedEntryLookup{EntryAdder: deps.Entries}
	if err := laptop.readHistory(t, deps); !errors.Is(err, errHistoryAccess) {
		t.Fatalf("entry lookup returned %v", err)
	}
	deps = laptop.getReadDeps()
	deps.Contents = failedContentStore{ContentKeeper: deps.Contents}
	if err := laptop.readHistory(t, deps); !errors.Is(err, errHistoryAccess) {
		t.Fatalf("content storage returned %v", err)
	}
	if len(laptop.getHistoryStates(t)) != 0 || len(laptop.fileEntries(t, "Beds/Tomatoes.md")) != 0 {
		t.Fatal("a failed read recorded a file or its entry")
	}
	laptop.receive(t.Context(), t)
	if len(laptop.fileEntries(t, "Beds/Tomatoes.md")) != 1 {
		t.Error("the retry did not import the entry")
	}
}
