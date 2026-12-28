package download_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"slices"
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
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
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

func (w *world) publish(t *testing.T, file transfer.File) (*syncv1.StoredRevision, stacktest.Meta) {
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
	return stored[0], stacktest.OpenMeta(t, w.vault.GetNewest().Key, stored[0].GetRevision())
}

func (w *world) publishBig(t *testing.T, path string, seed uint64) (*syncv1.StoredRevision, stacktest.Meta, *stacktest.Source) {
	t.Helper()
	source := stacktest.NewSource(path, bigSize, seed, stacktest.GetStart().Add(-time.Hour))
	w.p.A.Spy().Serve(source)
	stat := source.GetStat()
	stored, meta := w.publish(t, transfer.File{Path: path, ModifiedAt: stat.ModTime.UnixNano(), Stat: &stat})
	return stored, meta, source
}

func (w *world) input(stored *syncv1.StoredRevision, meta stacktest.Meta) transfer.DownloadInput {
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

func (w *world) getRanges(t *testing.T) []stacktest.PartLogEntry {
	t.Helper()
	var ranges []stacktest.PartLogEntry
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
	resumed := slices.IndexFunc(ranges, func(one stacktest.PartLogEntry) bool {
		return one.From == blobcipher.GetChunkOffset(chunkLog2, kept[0].NextChunk)
	})
	if resumed < 0 || slices.ContainsFunc(ranges[resumed:], func(one stacktest.PartLogEntry) bool { return one.From < ranges[resumed].From }) {
		t.Errorf("ranges read = %+v, want the reads after the break from the offset of chunk %d and no byte of the chunks kept again", ranges, kept[0].NextChunk)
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

func getFroms(ranges []stacktest.PartLogEntry) []int64 {
	froms := make([]int64, 0, len(ranges))
	for _, one := range ranges {
		froms = append(froms, one.From)
	}
	slices.Sort(froms)
	return froms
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
