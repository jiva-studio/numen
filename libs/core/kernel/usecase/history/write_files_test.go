package history_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	historyusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/history"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

func (d device) currentFile(t *testing.T) (historydomain.FileState, historydomain.File) {
	t.Helper()
	states, err := d.writeDeps.States.ListFiles(t.Context(), d.vault.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, state := range states {
		if !state.IsCurrent {
			continue
		}
		data, err := os.ReadFile(filepath.Join(d.vault.Path, ".numen", state.Name))
		if err != nil {
			t.Fatal(err)
		}
		file, err := d.writeDeps.Format.DecodeFile(t.Context(), data, historydomain.MaxSharedContentSize)
		if err != nil || state.Size != int64(len(data)) {
			t.Fatalf("file %s: size %d, recorded %d, error %v", state.Name, len(data), state.Size, err)
		}
		return state, file
	}
	t.Fatalf("no current file among %+v", states)
	return historydomain.FileState{}, historydomain.File{}
}

func TestWritingHistoryAppendsToTheCurrentFileAndReportsEachWrite(t *testing.T) {
	d := openDevice(t)
	var reports []domain.VaultID
	d.writeDeps.Report = func(id domain.VaultID) { reports = append(reports, id) }
	d.writeFiles = historyusecase.NewWriteFiles(d.writeDeps)
	d.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	d.flush(t)
	first, _ := d.currentFile(t)
	d.clock.Advance(time.Minute)
	d.write(t.Context(), t, "Beds/Tomatoes.md", "Water at night.\n")
	d.flush(t)
	d.flush(t)

	state, file := d.currentFile(t)
	if state.Name != first.Name || len(file.Entries) != 2 || len(file.Contents) != 3 {
		t.Fatalf("expected two changes in %s, got %+v with %d entries and %d contents", first.Name, state, len(file.Entries), len(file.Contents))
	}
	if !state.LastTime.Equal(file.Entries[1].Entry.Time) || !state.LastTime.After(first.LastTime) {
		t.Errorf("last time %v, entries %+v", state.LastTime, file.Entries)
	}
	if len(reports) != 2 || reports[0] != d.vault.ID || reports[1] != d.vault.ID {
		t.Errorf("reported vaults %v, want two writes of %s", reports, d.vault.ID)
	}
}

func TestWritingHistoryKeepsTheNewestChangeAtTheSizeLimit(t *testing.T) {
	d := openDevice(t)
	d.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	d.clock.Advance(time.Minute)
	d.write(t.Context(), t, "Beds/Peppers.md", "Water at night.\n")
	latest := d.fileEntries(t, "Beds/Peppers.md")[0]
	size, err := d.objects.GetContentSize(t.Context(), latest.HashAfter)
	if err != nil {
		t.Fatal(err)
	}
	// An entry takes an estimated 300 bytes in addition to its contents.
	d.limits.Limits.Size = 300 + size

	d.flush(t)

	_, file := d.currentFile(t)
	if len(file.Entries) != 1 || file.Entries[0].Entry.Path != latest.Path || len(file.Contents) != 1 {
		t.Fatalf("history at the limit = %+v, want only %s", file, latest.Path)
	}
	pending, err := d.writeDeps.Entries.ListUnwritten(t.Context(), d.vault.ID, d.clock.Now())
	if err != nil || len(pending) != 0 {
		t.Errorf("unwritten entries = %+v, %v, want none", pending, err)
	}
}

func TestHistoryWriteExcludesTheNewestEntryOneByteOverTheLimit(t *testing.T) {
	d := openDevice(t)
	d.write(t.Context(), t, "Beds/Peppers.md", "Water at night.\n")
	entry := d.fileEntries(t, "Beds/Peppers.md")[0]
	size, err := d.objects.GetContentSize(t.Context(), entry.HashAfter)
	if err != nil {
		t.Fatal(err)
	}
	d.limits.Limits.Size = 299 + size
	d.flush(t)
	if files := d.listFiles(t); len(files) != 0 {
		t.Errorf("files = %v, want no file for an entry over the limit", files)
	}
	pending, err := d.writeDeps.Entries.ListUnwritten(t.Context(), d.vault.ID, d.clock.Now())
	if err != nil || len(pending) != 0 {
		t.Errorf("pending = %v, error = %v, want no entries left to write", pending, err)
	}
}

func TestHistoryWriteWaitsForTheMergeWindowUnlessTheApplicationCloses(t *testing.T) {
	d := openDevice(t)
	d.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	if err := d.writeFiles.Execute(t.Context(), d.vault, false); err != nil {
		t.Fatal(err)
	}
	if files := d.listFiles(t); len(files) != 0 {
		t.Errorf("files during the merge window = %v, want none", files)
	}
	d.clock.Set(d.clock.Now().Add(-time.Hour))
	d.flush(t)
	_, file := d.currentFile(t)
	if len(file.Entries) != 1 {
		t.Errorf("saved %d entries, want the pending entry despite the clock change", len(file.Entries))
	}
}

func TestWriteStoresEntryWithoutContent(t *testing.T) {
	d := openDevice(t)
	d.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	d.historyFixture.trim(t, 0)

	d.flush(t)

	_, file := d.currentFile(t)
	if len(file.Entries) != 1 || len(file.Contents) != 0 {
		t.Errorf("saved history = %+v, want the entry alone", file)
	}
}

func TestWritingHistoryStartsANewFileWhenTheCurrentOneCannotBeRead(t *testing.T) {
	for _, reason := range []string{"missing", "damaged", "newer"} {
		t.Run(reason, func(t *testing.T) {
			d := openDevice(t)
			d.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
			d.flush(t)
			first, _ := d.currentFile(t)
			path := filepath.Join(d.vault.Path, ".numen", first.Name)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			switch reason {
			case "missing":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			case "damaged":
				d.put(t, filepath.Base(path), []byte("not a database"))
			case "newer":
				data[63] = historydomain.FileVersion + 1
				d.put(t, filepath.Base(path), data)
			}
			d.clock.Set(first.LastTime.Add(-time.Hour))
			d.write(t.Context(), t, "Beds/Peppers.md", "Water at night.\n")

			d.flush(t)

			state, file := d.currentFile(t)
			if state.Name == first.Name || len(file.Entries) != 1 || file.Entries[0].Entry.Time.Before(first.LastTime) {
				t.Fatalf("current file after %s = %+v, entries %+v", reason, state, file.Entries)
			}
		})
	}
}

type failingHistoryWrite struct {
	historyusecase.Files
	failure error
}

func (f failingHistoryWrite) Write(context.Context, domain.Vault, string, io.Reader) error {
	return f.failure
}

func TestWriteRetriesEntryAfterDiskFailure(t *testing.T) {
	d := openDevice(t)
	d.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	failure := errors.New("disk full")
	d.writeDeps.Files = failingHistoryWrite{Files: d.writeDeps.Files, failure: failure}
	d.writeDeps.Report = func(domain.VaultID) { t.Error("reported a write that failed") }
	writer := historyusecase.NewWriteFiles(d.writeDeps)

	if err := writer.Execute(t.Context(), d.vault, true); !errors.Is(err, failure) {
		t.Fatalf("write = %v, want %v", err, failure)
	}
	if files := d.listFiles(t); len(files) != 0 {
		t.Fatalf("files after a failed write = %v", files)
	}
	d.flush(t)
	_, file := d.currentFile(t)
	if len(file.Entries) != 1 {
		t.Errorf("retry wrote %d entries, want one", len(file.Entries))
	}
}

type unavailableHistoryLock struct{ failure error }

func (l unavailableHistoryLock) Claim(context.Context, domain.Vault, string) (func() error, error) {
	return nil, l.failure
}

func TestHistoryWriteWaitsForTheVaultAndReportsOtherLockFailures(t *testing.T) {
	d := openDevice(t)
	failure := errors.New("could not lock the folder")
	d.writeDeps.Lock = historyusecase.NewFilesLock(unavailableHistoryLock{failure: failure})
	if err := historyusecase.NewWriteFiles(d.writeDeps).Execute(t.Context(), d.vault, true); err != nil {
		t.Fatalf("an empty history asked for a lock: %v", err)
	}
	d.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	for _, reason := range []error{vault.ErrClaimed, edit.ErrNotExist} {
		d.writeDeps.Lock = historyusecase.NewFilesLock(unavailableHistoryLock{failure: reason})
		if err := historyusecase.NewWriteFiles(d.writeDeps).Execute(t.Context(), d.vault, true); err != nil {
			t.Fatalf("unavailable vault %v: %v", reason, err)
		}
	}
	d.writeDeps.Lock = historyusecase.NewFilesLock(unavailableHistoryLock{failure: failure})
	if err := historyusecase.NewWriteFiles(d.writeDeps).Execute(t.Context(), d.vault, true); !errors.Is(err, failure) {
		t.Errorf("lock failure = %v, want %v", err, failure)
	}
	d.flush(t)
	_, file := d.currentFile(t)
	if len(file.Entries) != 1 {
		t.Errorf("saved %d entries, want the deferred one", len(file.Entries))
	}
}

type failingHistoryContents struct {
	historyusecase.KeptContents
	sizeError error
	readError error
}

func (c failingHistoryContents) GetContentSize(ctx context.Context, hash string) (int64, error) {
	if c.sizeError != nil {
		return 0, c.sizeError
	}
	return c.KeptContents.GetContentSize(ctx, hash)
}

func (c failingHistoryContents) ReadContent(ctx context.Context, hash string) ([]byte, error) {
	if c.readError != nil {
		return nil, c.readError
	}
	return c.KeptContents.ReadContent(ctx, hash)
}

func TestHistoryWritePreservesEntriesAfterReadFailures(t *testing.T) {
	for _, stage := range []string{"size", "content", "state listing", "current file"} {
		t.Run(stage, func(t *testing.T) {
			d := openDevice(t)
			ctx := t.Context()
			d.write(ctx, t, "Beds/Tomatoes.md", "Water at noon.\n")
			d.flush(t)
			d.clock.Advance(time.Minute)
			d.write(ctx, t, "Beds/Peppers.md", "Water at night.\n")
			deps := d.writeDeps
			switch stage {
			case "size":
				deps.Contents = failingHistoryContents{KeptContents: deps.Contents, sizeError: errHistoryAccess}
			case "content":
				deps.Contents = failingHistoryContents{KeptContents: deps.Contents, readError: errHistoryAccess}
			case "state listing":
				deps.States = &historyStates{FileStates: deps.States, listFailure: 1}
			case "current file":
				deps.Files = &historyFiles{Files: deps.Files, openError: errHistoryAccess}
			}
			deps.Report = func(domain.VaultID) { t.Error("reported an unsuccessful write") }
			if err := historyusecase.NewWriteFiles(deps).Execute(ctx, d.vault, true); !errors.Is(err, errHistoryAccess) {
				t.Fatalf("write = %v, want %v", err, errHistoryAccess)
			}
			_, before := d.currentFile(t)
			if len(before.Entries) != 1 {
				t.Fatalf("before retry = %+v, want only the first entry", before.Entries)
			}
			d.flush(t)
			_, after := d.currentFile(t)
			if len(after.Entries) != 2 || after.Entries[1].Entry.Path != "Beds/Peppers.md" {
				t.Errorf("after retry = %+v, want both entries", after.Entries)
			}
		})
	}
}

func TestHistoryWriteReportsFailureListingTheNewFile(t *testing.T) {
	d := openDevice(t)
	d.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	deps := d.writeDeps
	deps.Files = &historyFiles{Files: deps.Files, listFailure: 1}
	deps.Report = func(domain.VaultID) { t.Error("reported a write without saving the file state") }
	if err := historyusecase.NewWriteFiles(deps).Execute(t.Context(), d.vault, true); !errors.Is(err, errHistoryAccess) {
		t.Errorf("write = %v, want %v", err, errHistoryAccess)
	}
	if files := d.listFiles(t); len(files) != 1 {
		t.Errorf("files = %v, want the file saved before the failed listing", files)
	}
}

type historyContentReads struct {
	historyusecase.KeptContents
	size  int64
	reads map[string]int
}

func (c historyContentReads) GetContentSize(context.Context, string) (int64, error) {
	return c.size, nil
}

func (c historyContentReads) ReadContent(ctx context.Context, hash string) ([]byte, error) {
	c.reads[hash]++
	return c.KeptContents.ReadContent(ctx, hash)
}

func TestHistoryWriteIncludesTheEntryThatPassesTheFileLimit(t *testing.T) {
	for _, tc := range []struct {
		name   string
		size   int64
		writes int
	}{
		{"two entries reach the limit", historydomain.FileSizeLimit/2 - 300, 1},
		{"two entries exceed the limit", historydomain.FileSizeLimit/2 - 299, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := openDevice(t)
			for _, path := range []string{"Beds/Peppers.md", "Beds/Beans.md", "Beds/Peas.md"} {
				d.write(t.Context(), t, path, "Water at noon.\n")
				d.clock.Advance(time.Minute)
			}
			reads := map[string]int{}
			d.writeDeps.Contents = historyContentReads{KeptContents: d.objects, size: tc.size, reads: reads}
			writes := 0
			d.writeDeps.Report = func(domain.VaultID) { writes++ }
			d.writeFiles = historyusecase.NewWriteFiles(d.writeDeps)
			d.flush(t)

			_, file := d.currentFile(t)
			if len(file.Entries) != 3 || len(file.Contents) != 1 {
				t.Fatalf("saved %d entries with %d contents, want three entries with one shared content", len(file.Entries), len(file.Contents))
			}
			hash := file.Entries[0].Entry.HashAfter
			if writes != tc.writes || len(reads) != 1 || reads[hash] != tc.writes {
				t.Errorf("writes = %d, reads = %v, want %d writes with one read of %s each", writes, reads, tc.writes, hash)
			}
		})
	}
}

type historyFormatFailure struct {
	historyusecase.FileFormat
}

func (historyFormatFailure) AppendToFile(context.Context, []byte, historydomain.File) ([]byte, error) {
	return nil, errHistoryAccess
}

func TestHistoryWriteReleasesTheClaimWhenEncodingFails(t *testing.T) {
	d := openDevice(t)
	d.write(t.Context(), t, "Beds/Peppers.md", "Water at night.\n")
	deps := d.writeDeps
	deps.Format = historyFormatFailure{FileFormat: deps.Format}
	deps.Report = func(domain.VaultID) { t.Error("reported a write after encoding failed") }
	if err := historyusecase.NewWriteFiles(deps).Execute(t.Context(), d.vault, true); !errors.Is(err, errHistoryAccess) {
		t.Fatalf("write = %v, want %v", err, errHistoryAccess)
	}
	if files := d.listFiles(t); len(files) != 0 {
		t.Fatalf("files after encoding failed = %v", files)
	}
	d.flush(t)
	_, file := d.currentFile(t)
	if len(file.Entries) != 1 || file.Entries[0].Entry.Path != "Beds/Peppers.md" {
		t.Errorf("retry saved %+v, want the released entry", file.Entries)
	}
}

type historyClaimFailure struct {
	historyusecase.Unwritten
}

func (historyClaimFailure) ClaimEntries(context.Context, []historydomain.EntryID, string, time.Time) ([]historydomain.SharedEntry, error) {
	return nil, errHistoryAccess
}

func TestHistoryWriteReportsClaimFailuresBeforeWritingOrSkipping(t *testing.T) {
	for _, name := range []string{"write", "skip"} {
		t.Run(name, func(t *testing.T) {
			d := openDevice(t)
			d.write(t.Context(), t, "Beds/Peppers.md", "Water at night.\n")
			if name == "skip" {
				d.limits.Limits.Size = 1
			}
			deps := d.writeDeps
			deps.Entries = historyClaimFailure{Unwritten: deps.Entries}
			deps.Report = func(domain.VaultID) { t.Error("reported a write after a failed claim") }
			if err := historyusecase.NewWriteFiles(deps).Execute(t.Context(), d.vault, true); !errors.Is(err, errHistoryAccess) {
				t.Fatalf("write = %v, want %v", err, errHistoryAccess)
			}
			if files := d.listFiles(t); len(files) != 0 {
				t.Fatalf("files after the failed claim = %v", files)
			}
			pending, err := d.writeDeps.Entries.ListUnwritten(t.Context(), d.vault.ID, d.clock.Now())
			if err != nil || len(pending) != 1 {
				t.Errorf("pending = %v, error = %v, want the entry left to write", pending, err)
			}
		})
	}
}

type historyReleaseFailure struct{}

func (historyReleaseFailure) Claim(context.Context, domain.Vault, string) (func() error, error) {
	return func() error { return errHistoryAccess }, nil
}

func TestHistoryLockReturnsBothWriteAndReleaseErrors(t *testing.T) {
	lock := historyusecase.NewFilesLock(historyReleaseFailure{})
	writeError := errors.New("write failed")
	err := lock.RunLocked(t.Context(), domain.Vault{}, func() error { return writeError })
	if !errors.Is(err, writeError) || !errors.Is(err, errHistoryAccess) {
		t.Errorf("lock returned %v, want the write and release errors", err)
	}
}
