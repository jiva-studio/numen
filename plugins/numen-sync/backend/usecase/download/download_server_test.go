package download_test

import (
	"bytes"
	"crypto/rand"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/blobcipher"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/assembly/groups"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/blobseal"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/digest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/storetest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/commit"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/download"
)

const (
	vaultID   domain.VaultID = "Test"
	bigSize                  = 65 << 20
	chunkLog2                = 20
)

type world struct {
	c     *stacktest.Session
	spy   *stacktest.SpyHost
	store *storetest.Store
	state *stacktest.State
	vault transfer.Vault
	use   *download.DownloadFile
}

func newWorld(t *testing.T) *world {
	t.Helper()
	c := stacktest.StartSession(t, stacktest.DefaultPlan)
	host := storetest.NewHost(vaultID)
	spy := stacktest.NewSpyHost(host, nil)
	state, blobs := c.NewState(spy), cloud.NewBlobs(c.Cloud.BlobAPI)
	return &world{c: c, spy: spy, store: host.Stores[vaultID], state: state, vault: c.CreateVault(t), use: groups.Downloads{
		Blobs: blobs, Parts: blobs, Decoder: blobseal.New(), Entries: state, Records: state, Host: spy, Digests: digest.Sha256{}, Clock: c.Clock, Progress: state,
	}.NewDownloads()}
}

func (w *world) publish(t *testing.T, file transfer.File) (*syncv1.StoredRevision, stacktest.Meta) {
	t.Helper()
	outcomes, err := commit.NewCommitRevisions(w.c.NewUploads(w.spy, w.state).NewCommitDeps()).Execute(t.Context(), ports.CommitInput{VaultID: vaultID, Vault: w.vault, Files: []transfer.File{file}})
	if err != nil {
		t.Fatal(err)
	}
	if outcomes[0].Status != transfer.Committed {
		t.Fatalf("the commit of %s = %+v, want committed", file.Path, outcomes[0])
	}
	stored := w.c.ReadChanges(t, w.vault.ID)
	if len(stored) != 1 {
		t.Fatalf("the server holds %d heads, want 1", len(stored))
	}
	return stored[0], stacktest.OpenMeta(t, w.vault.GetNewest().Key, stored[0].GetRevision())
}

func (w *world) publishBig(t *testing.T, path string, seed uint64) (*syncv1.StoredRevision, stacktest.Meta, *stacktest.Source) {
	t.Helper()
	source := stacktest.NewSource(path, bigSize, seed, stacktest.GetStart().Add(-time.Hour))
	w.spy.Serve(source)
	stat := source.GetStat()
	stored, meta := w.publish(t, transfer.File{Path: path, ModifiedAt: stat.ModTime.UnixNano(), Stat: &stat})
	return stored, meta, source
}

func (w *world) input(stored *syncv1.StoredRevision, meta stacktest.Meta) transfer.DownloadInput {
	rev := stored.GetRevision()
	return transfer.DownloadInput{
		Vault: vaultID, RemoteID: rev.GetVaultId(), FileID: rev.GetFileId(), Path: meta.Path, BlobID: rev.GetBlobId(),
		BlobHash: rev.GetBlobHash(), BlobSize: rev.GetBlobSize(), Key: [32]byte(meta.Key), Hash: meta.Hash, Size: meta.Size,
		HeadRev: stored.GetRevId(), Baseline: nil,
	}
}

func (w *world) readEntries(t *testing.T) []transfer.DownloadEntry {
	t.Helper()
	entries, err := w.state.ReadDownloads(t.Context(), vaultID)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func (w *world) getRanges(t *testing.T) []stacktest.PartLogEntry {
	t.Helper()
	var ranges []stacktest.PartLogEntry
	for _, one := range w.c.Server.GetPartLog(t) {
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
	if got := w.store.Files[name]; !bytes.Equal(got, content) {
		t.Errorf("the staged file holds %d bytes, want the %d bytes of the file", len(got), len(content))
	}
	if places := w.spy.GetPlaces(); len(places) != 0 {
		t.Errorf("placed = %+v, want none: staging does not place the file", places)
	}
}

func TestDownloadFile_StagesABigFileInChunksAndItOpensToTheFile(t *testing.T) {
	w := newWorld(t)
	stored, meta, source := w.publishBig(t, "Videos/Trip.bin", 1)

	name, err := w.use.Execute(t.Context(), w.input(stored, meta))

	if err != nil {
		t.Fatal(err)
	}
	staged := w.store.Files[name]
	if int64(len(staged)) != bigSize || note.Hash(staged) != source.GetStat().Hash {
		t.Errorf("the staged file has %d bytes and hash %s, want the file of %d bytes and hash %s", len(staged), note.Hash(staged), bigSize, source.GetStat().Hash)
	}
	froms := getFroms(w.getRanges(t))
	if !slices.Equal(froms, []int64{0, 16 << 20, 32 << 20, 48 << 20, 64 << 20}) {
		t.Errorf("parts read from %v, want the 5 parts of 16 MiB of the blob, each once", froms)
	}
	if places := w.spy.GetPlaces(); len(places) != 0 {
		t.Errorf("placed = %+v, want none: staging does not place the file", places)
	}
}

func TestDownloadFile_ContinuesFromTheChunkItReachedAfterABreak(t *testing.T) {
	w := newWorld(t)
	stored, meta, source := w.publishBig(t, "Videos/Trip.bin", 3)
	input := w.input(stored, meta)
	w.c.Server.StopAfterDownloadBytes(t, 64<<20)
	name, err := w.use.Execute(t.Context(), input)
	if err == nil || errors.Is(err, download.ErrIntegrity) {
		t.Fatalf("error = %v, want a break that is not damage", err)
	}
	kept := w.readEntries(t)
	if len(kept) != 1 || kept[0].NextChunk == 0 {
		t.Fatalf("entries after the break = %+v, want the position of the last whole chunk", kept)
	}
	if size := int64(len(w.store.Files[name])); size != checkedint.ClampUint64ToInt64(kept[0].NextChunk)<<chunkLog2-8 {
		t.Fatalf("staged size = %d, want the bytes of the %d chunks kept", size, kept[0].NextChunk)
	}
	w.c.Server.SetDown(false)

	if _, err := w.use.Execute(t.Context(), input); err != nil {
		t.Fatal(err)
	}

	staged := w.store.Files[name]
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

func getFroms(ranges []stacktest.PartLogEntry) []int64 {
	froms := make([]int64, 0, len(ranges))
	for _, one := range ranges {
		froms = append(froms, one.From)
	}
	slices.Sort(froms)
	return froms
}
