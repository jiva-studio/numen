package download_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/blobcipher"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/commit"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/download"
)

const (
	bigSize   = 65 << 20
	chunkLog2 = 20
)

type world struct {
	p     *synctest.Pair
	vault transfer.Vault
	use   *download.DownloadFile
}

func newWorld(t *testing.T) *world {
	t.Helper()
	p := synctest.NewPair(t)
	return &world{p: p, vault: p.GetVault(t), use: p.B.WireDeps().Downloads.NewDownloads()}
}

func (w *world) publish(t *testing.T, file transfer.File) (*syncv1.StoredRevision, synctest.Meta) {
	t.Helper()
	outcomes, err := commit.NewCommitRevisions(w.p.A.CommitDeps()).Execute(t.Context(), ports.CommitInput{VaultID: synctest.FirstVault, Vault: w.vault, Files: []transfer.File{file}})
	if err != nil {
		t.Fatal(err)
	}
	if outcomes[0].Status != transfer.Committed {
		t.Fatalf("the commit of %s = %+v, want committed", file.Path, outcomes[0])
	}
	stored := w.p.A.ReadChanges(t, w.vault.ID)
	if len(stored) != 1 {
		t.Fatalf("the server holds %d heads, want 1", len(stored))
	}
	return stored[0], synctest.OpenMeta(t, w.vault.GetNewest().Key, stored[0].GetRevision())
}

func (w *world) publishBig(t *testing.T, path string, seed uint64) (*syncv1.StoredRevision, synctest.Meta, *synctest.Source) {
	t.Helper()
	source := synctest.NewSource(path, bigSize, seed, synctest.GetStart().Add(-time.Hour))
	w.p.A.Spy().Serve(source)
	stat := source.GetStat()
	stored, meta := w.publish(t, transfer.File{Path: path, ModifiedAt: stat.ModTime.UnixNano(), Stat: &stat})
	return stored, meta, source
}

func (w *world) input(stored *syncv1.StoredRevision, meta synctest.Meta) transfer.DownloadInput {
	rev := stored.GetRevision()
	return transfer.DownloadInput{
		Vault: synctest.SecondVault, RemoteID: rev.GetVaultId(), FileID: rev.GetFileId(), Path: meta.Path, BlobID: rev.GetBlobId(),
		BlobHash: rev.GetBlobHash(), BlobSize: rev.GetBlobSize(), Key: [32]byte(meta.Key), Hash: meta.Hash, Size: meta.Size,
		HeadRev: stored.GetRevId(), Baseline: nil,
	}
}

func (w *world) readEntries(t *testing.T) []transfer.DownloadEntry {
	t.Helper()
	entries, err := w.p.B.State.ReadDownloads(t.Context(), synctest.SecondVault)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func (w *world) interruptDownload(t *testing.T, input transfer.DownloadInput) string {
	t.Helper()
	name, err := w.use.Execute(t.Context(), input)
	if err != nil {
		t.Logf("the download stopped as planned: %v", err)
	}
	return name
}

func (w *world) getStagedSize(t *testing.T, name string) (int64, bool) {
	t.Helper()
	files, err := w.p.B.Host.Store(synctest.SecondVault).List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if file.Name == name {
			return file.Size, true
		}
	}
	return 0, false
}

func (w *world) getRanges(t *testing.T) []synctest.PartLogEntry {
	t.Helper()
	var ranges []synctest.PartLogEntry
	for _, one := range w.p.Server.GetPartLog(t) {
		if one.Direction == "get-range" {
			ranges = append(ranges, one)
		}
	}
	return ranges
}

func TestDownloadFile_StagesASmallFileOfAnyKindByItsNameAndDoesNotPlaceIt(t *testing.T) {
	w := newWorld(t)
	content := make([]byte, 300_000)
	if _, err := rand.Read(content); err != nil {
		t.Fatal(err)
	}
	stored, meta := w.publish(t, transfer.File{Path: "Papers/Report.pdf", Content: content})

	name, err := w.use.Execute(t.Context(), w.input(stored, meta))

	if err != nil {
		t.Fatal(err)
	}
	if want := note.GetStoredName(stored.GetRevision().GetFileId()); name != want {
		t.Errorf("staged name = %q, want %q", name, want)
	}
	if got := w.p.B.ReadStoreFile(t, synctest.SecondVault, name); !bytes.Equal(got, content) {
		t.Errorf("the staged file holds %d bytes, want the %d bytes of the file", len(got), len(content))
	}
	if _, isThere := w.p.B.ReadNote(synctest.SecondVault, "Papers/Report.pdf"); isThere {
		t.Error("the file is in the vault: staging does not place it")
	}
}

func TestDownloadFile_StagesAnEmptyFile(t *testing.T) {
	w := newWorld(t)
	stored, meta := w.publish(t, transfer.File{Path: "Papers/Empty.pdf", Content: []byte{}})

	name, err := w.use.Execute(t.Context(), w.input(stored, meta))

	if err != nil {
		t.Fatal(err)
	}
	if size, isThere := w.getStagedSize(t, name); !isThere || size != 0 {
		t.Errorf("staged size = %d (there: %v), want an empty staged file", size, isThere)
	}
}

func TestDownloadFile_RefusesASmallBlobThatIsNotTheOneItsRevisionNamesAndStagesNothing(t *testing.T) {
	w := newWorld(t)
	stored, meta := w.publish(t, transfer.File{Path: "Papers/Report.pdf", Content: []byte("pdf bytes")})
	input := w.input(stored, meta)
	input.BlobHash = bytes.Repeat([]byte{1}, 32)

	_, err := w.use.Execute(t.Context(), input)

	if !errors.Is(err, download.ErrIntegrity) {
		t.Errorf("error = %v, want ErrIntegrity", err)
	}
	if _, isThere := w.getStagedSize(t, note.GetStoredName(stored.GetRevision().GetFileId())); isThere {
		t.Error("a staged file is left after a blob that did not match its hash")
	}
}

func TestDownloadFile_RefusesASmallBlobWhoseFileIsNotTheOneItsMetadataNames(t *testing.T) {
	w := newWorld(t)
	stored, meta := w.publish(t, transfer.File{Path: "Papers/Report.pdf", Content: []byte("pdf bytes")})
	input := w.input(stored, meta)
	input.Hash = note.Hash([]byte("other bytes"))

	_, err := w.use.Execute(t.Context(), input)

	if !errors.Is(err, download.ErrIntegrity) {
		t.Errorf("error = %v, want ErrIntegrity for a file whose hash is not the one of its metadata", err)
	}
}

func TestDownloadFile_StagesABigFileInChunksAndItOpensToTheFile(t *testing.T) {
	w := newWorld(t)
	stored, meta, source := w.publishBig(t, "Videos/Trip.bin", 1)

	name, err := w.use.Execute(t.Context(), w.input(stored, meta))

	if err != nil {
		t.Fatal(err)
	}
	staged := w.p.B.ReadStoreFile(t, synctest.SecondVault, name)
	if int64(len(staged)) != bigSize || note.Hash(staged) != source.GetStat().Hash {
		t.Errorf("the staged file has %d bytes and hash %s, want the file of %d bytes and hash %s", len(staged), note.Hash(staged), bigSize, source.GetStat().Hash)
	}
	froms := getFroms(w.getRanges(t))
	if !slices.Equal(froms, []int64{0, 16 << 20, 32 << 20, 48 << 20, 64 << 20}) {
		t.Errorf("parts read from %v, want the 5 parts of 16 MiB of the blob, each once", froms)
	}
	if _, isThere := w.p.B.ReadNote(synctest.SecondVault, "Videos/Trip.bin"); isThere {
		t.Error("the file is in the vault: staging does not place it")
	}
}

func TestDownloadFile_ForgetDropsTheStateOfAPlacedFile(t *testing.T) {
	w := newWorld(t)
	stored, meta, _ := w.publishBig(t, "Videos/Trip.bin", 2)
	if _, err := w.use.Execute(t.Context(), w.input(stored, meta)); err != nil {
		t.Fatal(err)
	}
	if kept := w.readEntries(t); len(kept) != 1 || kept[0].NextChunk == 0 {
		t.Fatalf("entries after the download = %+v, want the position it reached", kept)
	}

	if err := w.use.Forget(t.Context(), synctest.SecondVault, stored.GetRevision().GetFileId()); err != nil {
		t.Fatal(err)
	}

	if kept := w.readEntries(t); len(kept) != 0 {
		t.Errorf("entries after Forget = %+v, want none", kept)
	}
}

func TestDownloadFile_ContinuesFromTheChunkItReachedAfterABreak(t *testing.T) {
	w := newWorld(t)
	stored, meta, source := w.publishBig(t, "Videos/Trip.bin", 3)
	input := w.input(stored, meta)
	w.p.Server.StopAfterDownloadBytes(t, 64<<20)
	name, err := w.use.Execute(t.Context(), input)
	if err == nil || errors.Is(err, download.ErrIntegrity) {
		t.Fatalf("error = %v, want a break that is not damage", err)
	}
	kept := w.readEntries(t)
	if len(kept) != 1 || kept[0].NextChunk == 0 {
		t.Fatalf("entries after the break = %+v, want the position of the last whole chunk", kept)
	}
	if size, _ := w.getStagedSize(t, name); size != checkedint.ClampUint64ToInt64(kept[0].NextChunk)<<chunkLog2-8 {
		t.Fatalf("staged size = %d, want the bytes of the %d chunks kept", size, kept[0].NextChunk)
	}
	w.p.Server.SetDown(false)

	if _, err := w.use.Execute(t.Context(), input); err != nil {
		t.Fatal(err)
	}

	staged := w.p.B.ReadStoreFile(t, synctest.SecondVault, name)
	if note.Hash(staged) != source.GetStat().Hash {
		t.Error("the file after the break is not the file")
	}
	ranges := w.getRanges(t)
	resumed := slices.IndexFunc(ranges, func(one synctest.PartLogEntry) bool {
		return one.From == blobcipher.GetChunkOffset(chunkLog2, kept[0].NextChunk)
	})
	if resumed < 0 || slices.ContainsFunc(ranges[resumed:], func(one synctest.PartLogEntry) bool { return one.From < ranges[resumed].From }) {
		t.Errorf("ranges read = %+v, want the reads after the break from the offset of chunk %d and no byte of the chunks kept again", ranges, kept[0].NextChunk)
	}
}

func TestDownloadFile_StartsAgainWhenTheStagedFileIsNotTheSizeTheStateRecords(t *testing.T) {
	w := newWorld(t)
	stored, meta, source := w.publishBig(t, "Videos/Trip.bin", 4)
	input := w.input(stored, meta)
	w.p.Server.StopAfterDownloadBytes(t, 64<<20)
	name := w.interruptDownload(t, input)
	if kept := w.readEntries(t); len(kept) != 1 || kept[0].NextChunk == 0 {
		t.Fatalf("entries after the break = %+v, want a kept position", kept)
	}
	if err := w.p.B.Host.Store(synctest.SecondVault).Append(t.Context(), name, []byte("x")); err != nil {
		t.Fatal(err)
	}
	w.p.Server.SetDown(false)
	before := len(w.getRanges(t))

	if _, err := w.use.Execute(t.Context(), input); err != nil {
		t.Fatal(err)
	}

	if note.Hash(w.p.B.ReadStoreFile(t, synctest.SecondVault, name)) != source.GetStat().Hash {
		t.Error("the file after a staged file of another size is not the file")
	}
	if froms := getFroms(w.getRanges(t)[before:]); !slices.Contains(froms, 0) {
		t.Errorf("parts read again from %v, want the blob read again from its start", froms)
	}
}

func TestDownloadFile_RefusesABigBlobThatDoesNotOpenAndDropsWhatItStaged(t *testing.T) {
	w := newWorld(t)
	stored, meta, _ := w.publishBig(t, "Videos/Trip.bin", 5)
	w.p.Server.SetBlobCorruption(true)

	_, err := w.use.Execute(t.Context(), w.input(stored, meta))

	if !errors.Is(err, download.ErrIntegrity) {
		t.Errorf("error = %v, want ErrIntegrity for a blob that is damaged", err)
	}
	if _, isThere := w.getStagedSize(t, note.GetStoredName(stored.GetRevision().GetFileId())); isThere {
		t.Error("a staged file is left after a damaged blob")
	}
	if kept := w.readEntries(t); len(kept) != 0 {
		t.Errorf("entries = %+v, want none after a damaged blob", kept)
	}
}

func TestDownloadFile_RefusesABigBlobWhoseHashIsNotTheOneOfItsRevision(t *testing.T) {
	w := newWorld(t)
	stored, meta, _ := w.publishBig(t, "Videos/Trip.bin", 6)
	input := w.input(stored, meta)
	input.BlobHash = bytes.Repeat([]byte{2}, 32)

	_, err := w.use.Execute(t.Context(), input)

	if !errors.Is(err, download.ErrIntegrity) {
		t.Errorf("error = %v, want ErrIntegrity", err)
	}
	if _, isThere := w.getStagedSize(t, note.GetStoredName(stored.GetRevision().GetFileId())); isThere {
		t.Error("a staged file is left after a blob whose hash differs from its revision")
	}
}

func TestDownloadFile_SweepDeletesTheStagedFilesNoDownloadNamesAndNothingElse(t *testing.T) {
	w := newWorld(t)
	stored, meta, _ := w.publishBig(t, "Videos/Trip.bin", 7)
	w.p.Server.StopAfterDownloadBytes(t, 64<<20)
	named := w.interruptDownload(t, w.input(stored, meta))
	store := w.p.B.Host.Store(synctest.SecondVault)
	if err := store.Write(t.Context(), "0badc0de.part", []byte("left behind")); err != nil {
		t.Fatal(err)
	}
	w.p.B.Vaults.Store().With(synctest.SecondVault).WriteFile("notes.json", []byte("{}"))

	if err := w.use.Sweep(t.Context(), synctest.SecondVault); err != nil {
		t.Fatal(err)
	}

	if _, isThere := w.getStagedSize(t, "0badc0de.part"); isThere {
		t.Error("a staged file that no download names is still there")
	}
	if _, isThere := w.getStagedSize(t, named); !isThere {
		t.Error("the staged file of a download that is kept was swept")
	}
	if _, isThere := w.getStagedSize(t, "notes.json"); !isThere {
		t.Error("a file of the plugin that is not a staged file was swept")
	}
}

func TestDownloadFile_DiscardDeletesTheStagedFileAndItsState(t *testing.T) {
	w := newWorld(t)
	stored, meta, _ := w.publishBig(t, "Videos/Trip.bin", 8)
	w.p.Server.StopAfterDownloadBytes(t, 64<<20)
	name := w.interruptDownload(t, w.input(stored, meta))

	if err := w.use.Discard(t.Context(), synctest.SecondVault, stored.GetRevision().GetFileId()); err != nil {
		t.Fatal(err)
	}

	if _, isThere := w.getStagedSize(t, name); isThere {
		t.Error("the staged file is still there after Discard")
	}
	if kept := w.readEntries(t); len(kept) != 0 {
		t.Errorf("entries = %+v, want none after Discard", kept)
	}
}

type recordedEntries struct {
	ports.DownloadEntries
	positions []uint64
}

func (r *recordedEntries) WriteDownloads(ctx context.Context, id domain.VaultID, entries []transfer.DownloadEntry) error {
	for _, entry := range entries {
		r.positions = append(r.positions, entry.NextChunk)
	}
	return r.DownloadEntries.WriteDownloads(ctx, id, entries)
}

func TestDownloadFile_KeepsItsPositionOnceEvery32MiBAndNotAfterEveryChunk(t *testing.T) {
	w := newWorld(t)
	wired := w.p.B.WireDeps()
	recorded := &recordedEntries{DownloadEntries: wired.Downloads.Entries}
	wired.Downloads.Entries = recorded
	w.use = wired.Downloads.NewDownloads()
	stored, meta, _ := w.publishBig(t, "Videos/Trip.bin", 3)

	if _, err := w.use.Execute(t.Context(), w.input(stored, meta)); err != nil {
		t.Fatal(err)
	}

	if len(recorded.positions) != 2 || recorded.positions[0] < 32 || recorded.positions[1] < recorded.positions[0]+32 {
		t.Errorf("positions written = %v, want two, 32 chunks apart, for a file of 65 chunks", recorded.positions)
	}
}

func TestDownloadFile_SweepKeepsAStagedFileWhileItIsHeldAndDeletesItAfter(t *testing.T) {
	w := newWorld(t)
	store := w.p.B.Host.Store(synctest.SecondVault)
	if err := store.Write(t.Context(), "fetch-0bad.part", []byte("coming in")); err != nil {
		t.Fatal(err)
	}

	release := w.use.Hold(synctest.SecondVault, "fetch-0bad.part")
	if err := w.use.Sweep(t.Context(), synctest.SecondVault); err != nil {
		t.Fatal(err)
	}
	if _, isThere := w.getStagedSize(t, "fetch-0bad.part"); !isThere {
		t.Fatal("a staged file that is held was swept")
	}
	release()
	if err := w.use.Sweep(t.Context(), synctest.SecondVault); err != nil {
		t.Fatal(err)
	}
	if _, isThere := w.getStagedSize(t, "fetch-0bad.part"); isThere {
		t.Error("a staged file that is not held any more is still there")
	}
}

func TestDownloadFile_APassKeepsTheStagedFileOfAFetchOnDemandThatIsInFlight(t *testing.T) {
	w := newWorld(t)
	store := w.p.B.Host.Store(synctest.SecondVault)
	if err := store.Write(t.Context(), "fetch-0bad.part", []byte("coming in")); err != nil {
		t.Fatal(err)
	}
	release := w.p.B.FetchDeps().Stage.Hold(synctest.SecondVault, "fetch-0bad.part")
	defer release()

	if err := w.p.B.Sync(t.Context(), synctest.SecondVault); err != nil {
		t.Fatalf("pass over %s: %v", synctest.SecondVault, err)
	}

	if _, isThere := w.getStagedSize(t, "fetch-0bad.part"); !isThere {
		t.Error("the pass swept the staged file that a fetch on demand holds")
	}
}

func getFroms(ranges []synctest.PartLogEntry) []int64 {
	froms := make([]int64, 0, len(ranges))
	for _, one := range ranges {
		froms = append(froms, one.From)
	}
	slices.Sort(froms)
	return froms
}

// pausedBlobs holds the first read of the first part of a blob until release, and counts the reads of a first part:
// each download that reads the blob from its start reads it once.
type pausedBlobs struct {
	ports.BlobParts
	reached chan struct{}
	release chan struct{}
	starts  atomic.Int32
}

func (p *pausedBlobs) GetBlobPart(ctx context.Context, vault, blob []byte, from, size int64) ([]byte, error) {
	if from == 0 && p.starts.Add(1) == 1 {
		close(p.reached)
		<-p.release
	}
	return p.BlobParts.GetBlobPart(ctx, vault, blob, from, size)
}

// watchedContext tells when something first waits for its end: a download that waits for its turn does.
type watchedContext struct {
	context.Context
	once    sync.Once
	watched chan struct{}
}

func (c *watchedContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.watched) })
	return c.Context.Done()
}

func TestDownloadFile_TwoDownloadsOfOneFile_TakeTurnsAndStageTheFile(t *testing.T) {
	w := newWorld(t)
	wired := w.p.B.WireDeps()
	paused := &pausedBlobs{BlobParts: wired.Downloads.Parts, reached: make(chan struct{}), release: make(chan struct{}), starts: atomic.Int32{}}
	wired.Downloads.Parts = paused
	w.use = wired.Downloads.NewDownloads()
	stored, meta, source := w.publishBig(t, "Videos/Trip.bin", 5)
	input := w.input(stored, meta)
	first := make(chan error, 1)
	go func() {
		_, err := w.use.Execute(t.Context(), input)
		first <- err
	}()
	select {
	case <-paused.reached:
	case err := <-first:
		t.Fatalf("the first download ended before it read the blob: %v", err)
	}
	second := make(chan error, 1)
	waiting := &watchedContext{Context: t.Context(), once: sync.Once{}, watched: make(chan struct{})}
	go func() {
		_, err := w.use.Execute(waiting, input)
		second <- err
	}()

	select {
	case <-waiting.watched:
	case <-time.After(5 * time.Second):
		t.Fatal("the second download never waited")
	}
	isOverlapped := paused.starts.Load() > 1
	close(paused.release)

	if isOverlapped {
		t.Error("the second download of the file read the blob while the first one read it")
	}
	for _, done := range []chan error{first, second} {
		if err := <-done; err != nil {
			t.Errorf("a download of the file failed: %v", err)
		}
	}
	staged := w.p.B.ReadStoreFile(t, synctest.SecondVault, note.GetStoredName(input.FileID))
	if note.Hash(staged) != source.GetStat().Hash {
		t.Error("the staged file is not the file")
	}
}

type heldAbsent struct {
	ports.Absent
	reached chan struct{}
	release chan struct{}
}

func (a heldAbsent) ListAbsentFiles(ctx context.Context) ([]host.AbsentFile, error) {
	close(a.reached)
	<-a.release
	return a.Absent.ListAbsentFiles(ctx)
}

type heldAbsentHost struct {
	ports.Host
	absent heldAbsent
}

func (h heldAbsentHost) GetAbsent(id domain.VaultID) ports.Absent {
	h.absent.Absent = h.Host.GetAbsent(id)
	return h.absent
}

func TestDownloadFile_Sweep_ListsTheAbsentFilesWithoutLockingTheDownloadsOfTheVault(t *testing.T) {
	w := newWorld(t)
	wired := w.p.B.WireDeps()
	absent := heldAbsent{Absent: nil, reached: make(chan struct{}), release: make(chan struct{})}
	wired.Downloads.Host = heldAbsentHost{Host: wired.Downloads.Host, absent: absent}
	w.use = wired.Downloads.NewDownloads()
	if err := w.p.B.Host.Store(synctest.SecondVault).Write(t.Context(), "fetch-0bad.part", []byte("coming in")); err != nil {
		t.Fatal(err)
	}
	swept := make(chan error, 1)
	go func() { swept <- w.use.Sweep(t.Context(), synctest.SecondVault) }()
	<-absent.reached
	forgot := make(chan error, 1)
	go func() { forgot <- w.use.Forget(t.Context(), synctest.SecondVault, []byte("0123456789abcdef")) }()

	select {
	case err := <-forgot:
		if err != nil {
			t.Errorf("forget: %v", err)
		}
	case <-time.After(time.Second):
		t.Error("a placed file waited for the sweep to read the absent files of the vault")
	}
	close(absent.release)
	if err := <-swept; err != nil {
		t.Fatal(err)
	}
}
