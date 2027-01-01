package history_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/historyfile"
	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/derivedfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	historyusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/history"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// device is one device with its own index, contents and copy of the vault, over the use cases of the history files.
type device struct {
	historyFixture
	writeFiles *historyusecase.WriteFiles
	writeDeps  historyusecase.WriteFilesDeps
	read       *historyusecase.ReadFiles
	trim       *historyusecase.TrimFiles
	drop       *historyusecase.DropFile
	deletes    *textversion.HistoryData
	limits     *testsupport.HistoryLimits
	skipped    *[]error
}

func openDevice(t *testing.T) device {
	t.Helper()
	f := openHistoryFixtureWith(t, map[string]string{"Beds/Tomatoes.md": "Water every morning.\n"}, testsupport.GetMachineEntropy())
	repository := f.db.Vaults().History()
	files := derivedfile.DataFiles{}
	lock := historyusecase.NewFilesLock(files)
	limits := testsupport.NewHistoryLimits()
	format := historyfile.Codec{}
	states := f.db.Vaults().HistoryFiles()
	ignore := func(domain.VaultID) {}
	writeDeps := historyusecase.WriteFilesDeps{
		Lock: lock, Files: files, Format: format, States: states, Entries: states, Contents: f.objects,
		Clock: f.clock, Entropy: testsupport.GetMachineEntropy(), Limits: limits, Report: ignore,
	}
	return device{
		historyFixture: f,
		limits:         limits,
		skipped:        &[]error{},
		writeDeps:      writeDeps,
		writeFiles:     historyusecase.NewWriteFiles(writeDeps),
		read: historyusecase.NewReadFiles(historyusecase.ReadFilesDeps{
			Lock: lock, Files: files, Format: format, States: states, Entries: states, Contents: f.objects,
			Clock: f.clock, Limits: limits,
		}),
		trim: historyusecase.NewTrimFiles(historyusecase.TrimFilesDeps{
			Lock: lock, Files: files, States: states, Entries: states, Clock: f.clock, Limits: limits,
			Report: ignore,
		}),
		drop: historyusecase.NewDropFile(states),
		deletes: textversion.NewHistoryData(textversion.HistoryDataDeps{
			Files: files, Entries: states, References: repository, Contents: f.objects,
			Timer: f.clock, Report: ignore,
		}),
	}
}

func (d device) flush(t *testing.T) {
	t.Helper()
	if err := d.writeFiles.Execute(t.Context(), d.vault, true); err != nil {
		t.Fatal(err)
	}
}

func (d device) receive(ctx context.Context, t *testing.T) {
	t.Helper()
	report := func(err error) { *d.skipped = append(*d.skipped, err) }
	if err := d.read.Execute(ctx, d.vault, report); err != nil {
		t.Fatal(err)
	}
}

func (d device) listFiles(t *testing.T) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(d.vault.Path, ".numen", "history", "*.db"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, one := range found {
		names = append(names, filepath.Base(one))
	}
	return names
}

func (d device) sendTo(t *testing.T, other device) {
	t.Helper()
	for _, name := range d.listFiles(t) {
		data, err := os.ReadFile(filepath.Join(d.vault.Path, ".numen", "history", name))
		if err != nil {
			t.Fatal(err)
		}
		other.put(t, name, data)
	}
}

func (d device) put(t *testing.T, name string, data []byte) {
	t.Helper()
	folder := filepath.Join(d.vault.Path, ".numen", "history")
	if err := os.MkdirAll(folder, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, name), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTheEntriesOfADeviceArriveOnAnotherWithTheirContents(t *testing.T) {
	phone, laptop := openDevice(t), openDevice(t)
	phone.write(t.Context(), t, "Beds/Tomatoes.md", "Water every evening.\n")
	phone.flush(t)

	phone.sendTo(t, laptop)
	laptop.receive(t.Context(), t)
	laptop.receive(t.Context(), t)

	got := laptop.fileEntries(t, "Beds/Tomatoes.md")
	if len(got) != 1 {
		t.Fatalf("%d entries after reading the file twice, want one", len(got))
	}
	if !laptop.isContentKept(t, got[0].HashAfter) || !laptop.isContentKept(t, got[0].HashBefore) {
		t.Error("the texts before and after did not arrive")
	}
	if revision, _ := laptop.db.Vaults().HistoryFiles().GetRevision(laptop.vault.ID); revision != 1 {
		t.Errorf("%d changes counted, want one", revision)
	}
}

func TestOfflineEditsOfTwoDevicesEndUpInBothHistoriesOnce(t *testing.T) {
	phone, laptop := openDevice(t), openDevice(t)
	phone.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	laptop.write(t.Context(), t, "Beds/Tomatoes.md", "Water at night.\n")
	phone.flush(t)
	laptop.flush(t)

	phone.sendTo(t, laptop)
	laptop.sendTo(t, phone)
	phone.receive(t.Context(), t)
	laptop.receive(t.Context(), t)

	for name, one := range map[string]device{"phone": phone, "laptop": laptop} {
		if got := one.fileEntries(t, "Beds/Tomatoes.md"); len(got) != 2 {
			t.Errorf("the %s has %d entries, want 2", name, len(got))
		}
	}
}

func TestTwoVaultsOfOneIndexReadTheSameFiles(t *testing.T) {
	phone, laptop := openDevice(t), openDevice(t)
	phone.write(t.Context(), t, "Beds/Tomatoes.md", "Water every evening.\n")
	phone.flush(t)
	second := laptop
	second.vault = vaulttest.NewVault(t, map[string]string{"Beds/Tomatoes.md": "Water every evening.\n"})

	for _, one := range []device{laptop, second} {
		phone.sendTo(t, one)
		one.receive(t.Context(), t)
	}

	want := phone.fileEntries(t, "Beds/Tomatoes.md")[0].HashAfter
	for name, one := range map[string]device{"first": laptop, "second": second} {
		if got := one.fileEntries(t, "Beds/Tomatoes.md"); len(got) != 1 || got[0].HashAfter != want {
			t.Errorf("the %s vault has the entries %+v, want the one of the file", name, got)
		}
	}
}

func TestReadingTheCurrentFileAgainAddsNoEntryAndKeepsItCurrent(t *testing.T) {
	phone := openDevice(t)
	phone.write(t.Context(), t, "Beds/Tomatoes.md", "Water every evening.\n")
	phone.flush(t)
	states := phone.db.Vaults().HistoryFiles()
	before, err := states.ListFiles(t.Context(), phone.vault.ID)
	if err != nil || len(before) != 1 || !before[0].IsCurrent {
		t.Fatalf("files %+v, %v, want one that is current", before, err)
	}
	state := before[0]
	state.ModTime = time.Unix(0, -1)
	if err := states.SaveFile(t.Context(), phone.vault.ID, state); err != nil {
		t.Fatal(err)
	}

	phone.receive(t.Context(), t)

	after, err := states.ListFiles(t.Context(), phone.vault.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(after, before) {
		t.Errorf("the state is %+v, want %+v", after, before)
	}
	if got := phone.fileEntries(t, "Beds/Tomatoes.md"); len(got) != 1 {
		t.Errorf("%d entries after reading the file again, want one", len(got))
	}
}

func TestSaveAfterWriteMakesNewEntry(t *testing.T) {
	phone := openDevice(t)
	phone.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	phone.flush(t)

	phone.write(t.Context(), t, "Beds/Tomatoes.md", "Water at night.\n")

	if got := phone.fileEntries(t, "Beds/Tomatoes.md"); len(got) != 2 {
		t.Fatalf("%d entries, want the written one and the new save", len(got))
	}
}

func TestAnEntryIsNeverEarlierThanTheLastOneInItsFile(t *testing.T) {
	phone := openDevice(t)
	phone.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	phone.flush(t)
	written := phone.fileEntries(t, "Beds/Tomatoes.md")[0].Time

	phone.clock.Set(written.Add(-time.Hour))
	phone.write(t.Context(), t, "Beds/Peppers.md", "Water at night.\n")

	if got := phone.fileEntries(t, "Beds/Peppers.md")[0].Time; got.Before(written) {
		t.Errorf("the entry is at %v, before the last one of the file at %v", got, written)
	}
}

func TestWriteSkipsEntryInsideMergeWindow(t *testing.T) {
	phone := openDevice(t)
	phone.limits.Limits.MergeWindow = time.Minute
	phone.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")

	if err := phone.writeFiles.Execute(t.Context(), phone.vault, false); err != nil {
		t.Fatal(err)
	}

	if got := phone.listFiles(t); len(got) != 0 {
		t.Errorf("wrote %v within the merge window", got)
	}
}

func TestAFilePastItsSizeIsClosedAndANewOneStarted(t *testing.T) {
	phone := openDevice(t)
	for seed := range uint64(300) {
		phone.write(t.Context(), t, "Beds/Tomatoes.md", getProse(seed))
		phone.clock.Advance(time.Minute)
	}
	phone.flush(t)
	states, err := phone.db.Vaults().HistoryFiles().ListFiles(t.Context(), phone.vault.ID)
	if err != nil {
		t.Fatal(err)
	}
	closed := map[string][]byte{}
	for _, state := range states {
		if state.IsCurrent {
			continue
		}
		if closed[state.Name], err = os.ReadFile(filepath.Join(phone.vault.Path, ".numen", state.Name)); err != nil {
			t.Fatal(err)
		}
	}
	if len(closed) == 0 {
		t.Fatalf("files %v, want a closed one", states)
	}

	phone.write(t.Context(), t, "Beds/Tomatoes.md", "Water at night.\n")
	phone.flush(t)

	for name, before := range closed {
		after, err := os.ReadFile(filepath.Join(phone.vault.Path, ".numen", name))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(before, after) {
			t.Errorf("the closed file %s changed", name)
		}
	}
}

func TestFlushWritesEntryOfUnfinishedWrite(t *testing.T) {
	phone := openDevice(t)
	phone.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	states := phone.db.Vaults().HistoryFiles()
	pending, err := states.ListUnwritten(t.Context(), phone.vault.ID, phone.clock.Now().Add(time.Hour))
	if err != nil || len(pending) == 0 {
		t.Fatalf("unwritten %v, %v", pending, err)
	}
	ids := []historydomain.EntryID{pending[0].Entry.ID}
	if _, err := states.ClaimEntries(t.Context(), ids, historydomain.PendingPrefix+"history/lost.db", time.Time{}); err != nil {
		t.Fatal(err)
	}

	phone.flush(t)

	if got := phone.fileEntries(t, "Beds/Tomatoes.md"); len(got) == 0 {
		t.Error("the entry is in no file")
	}
}

func TestADamagedFileIsReportedOnceAndTheOthersAreRead(t *testing.T) {
	phone, laptop := openDevice(t), openDevice(t)
	phone.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	phone.flush(t)
	phone.sendTo(t, laptop)
	laptop.put(t, "broken.db", []byte("not a database"))

	laptop.receive(t.Context(), t)
	laptop.receive(t.Context(), t)

	if len(*laptop.skipped) != 1 {
		t.Errorf("reported %v, want the damaged file once", *laptop.skipped)
	}
	if got := laptop.fileEntries(t, "Beds/Tomatoes.md"); len(got) != 1 {
		t.Errorf("%d entries of the good file, want one", len(got))
	}
}

func TestTrimKeepsFileOfNewerFormat(t *testing.T) {
	phone, laptop := openDevice(t), openDevice(t)
	phone.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	phone.flush(t)
	phone.sendTo(t, laptop)
	laptop.receive(t.Context(), t)
	name := laptop.listFiles(t)[0]
	data, err := os.ReadFile(filepath.Join(laptop.vault.Path, ".numen", "history", name))
	if err != nil {
		t.Fatal(err)
	}
	// The last byte of the user_version of the database header.
	data[63] = historydomain.FileVersion + 1
	laptop.put(t, name, append(data, 0))
	laptop.receive(t.Context(), t)
	laptop.limits.Limits.Size = 1

	if err := laptop.trim.Trim(t.Context(), laptop.vault); err != nil {
		t.Fatal(err)
	}

	if got := laptop.listFiles(t); len(got) != 1 {
		t.Errorf("files %v, want the newer one left", got)
	}
}

func TestPastTheLimitTheFileWithTheOldestLastEntryGoesWithItsEntries(t *testing.T) {
	phone := openDevice(t)
	phone.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	phone.flush(t)
	phone.limits.Limits.Size = 1

	if err := phone.trim.Trim(t.Context(), phone.vault); err != nil {
		t.Fatal(err)
	}

	if got := phone.listFiles(t); len(got) != 0 {
		t.Errorf("files %v past the limit", got)
	}
	if got := phone.fileEntries(t, "Beds/Tomatoes.md"); len(got) != 0 {
		t.Errorf("%d entries of a deleted file", len(got))
	}
}

func TestAFileThatIsMissingKeepsItsEntries(t *testing.T) {
	phone := openDevice(t)
	phone.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	phone.flush(t)
	if err := os.RemoveAll(filepath.Join(phone.vault.Path, ".numen", "history")); err != nil {
		t.Fatal(err)
	}

	phone.receive(t.Context(), t)
	if err := phone.trim.Trim(t.Context(), phone.vault); err != nil {
		t.Fatal(err)
	}

	if got := phone.fileEntries(t, "Beds/Tomatoes.md"); len(got) != 1 {
		t.Errorf("%d entries, want the one of the missing file", len(got))
	}
}

func TestRemovedFileDropsItsEntries(t *testing.T) {
	phone := openDevice(t)
	phone.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	phone.flush(t)

	err := phone.drop.Execute(t.Context(), phone.vault.ID, historydomain.DataID, "history/"+phone.listFiles(t)[0])
	if err != nil {
		t.Fatal(err)
	}

	if got := phone.fileEntries(t, "Beds/Tomatoes.md"); len(got) != 0 {
		t.Errorf("%d entries of a deleted file", len(got))
	}
}

func TestDeleteDataRemovesEveryEntryFileAndContentOfTheVault(t *testing.T) {
	phone := openDevice(t)
	phone.write(t.Context(), t, "Beds/Tomatoes.md", "Water at noon.\n")
	phone.flush(t)
	phone.write(t.Context(), t, "Beds/Peppers.md", "Water at night.\n")
	kept := phone.fileEntries(t, "Beds/Peppers.md")[0].HashAfter

	if err := phone.deletes.RemoveData(t.Context(), phone.vault); err != nil {
		t.Fatal(err)
	}

	if got := phone.listFiles(t); len(got) != 0 {
		t.Errorf("files %v left", got)
	}
	left := len(phone.fileEntries(t, "Beds/Tomatoes.md")) + len(phone.fileEntries(t, "Beds/Peppers.md"))
	if left != 0 {
		t.Errorf("%d entries left", left)
	}
	if phone.isContentKept(t, kept) {
		t.Error("a content no entry names is kept")
	}
}
