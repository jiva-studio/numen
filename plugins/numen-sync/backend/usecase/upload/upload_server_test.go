package upload_test

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/blobcipher"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/storetest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/upload"
)

const (
	vaultID  domain.VaultID = "Test"
	bigSize                 = 65 << 20
	partSize                = 16 << 20
)

type world struct {
	c     *stacktest.Session
	spy   *stacktest.SpyHost
	state *stacktest.State
	vault transfer.Vault
	use   *upload.UploadFile
}

func newWorld(t *testing.T) *world {
	t.Helper()
	c := stacktest.StartSession(t, stacktest.DefaultPlan)
	spy := stacktest.NewSpyHost(storetest.NewHost(vaultID), nil)
	state := c.NewState(spy)
	return &world{c: c, spy: spy, state: state, vault: c.CreateVault(t), use: c.NewUploads(spy, state).NewUploadFile()}
}

func newFileID(t *testing.T) []byte {
	t.Helper()
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (w *world) input(path string, stat domain.FileStat, fileID []byte) transfer.UploadInput {
	return transfer.UploadInput{Vault: vaultID, RemoteID: w.vault.ID, Path: path, Stat: stat, FileID: fileID, ParentRev: nil}
}

func (w *world) readEntries(t *testing.T) []transfer.UploadEntry {
	t.Helper()
	entries, err := w.state.ReadUploads(t.Context(), vaultID)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func (w *world) putParts(t *testing.T) []stacktest.PartLogEntry {
	t.Helper()
	var parts []stacktest.PartLogEntry
	for _, one := range w.c.Server.GetPartLog(t) {
		if one.Direction == "put" {
			parts = append(parts, one)
		}
	}
	return parts
}

// sourceAt reads a source as the sealer reads a plain file.
type sourceAt struct{ source *stacktest.Source }

func (s sourceAt) ReadAt(p []byte, off int64) (int, error) {
	got := s.source.GetBytes(off, int64(len(p)))
	copy(p, got)
	if len(got) < len(p) {
		return len(got), io.EOF
	}
	return len(got), nil
}

func getStoredHash(t *testing.T, source *stacktest.Source, key [32]byte, fileID, salt []byte) [32]byte {
	t.Helper()
	sealer, err := blobcipher.NewSealer(key, [16]byte(fileID), [16]byte(salt), source.GetStat().Size)
	if err != nil {
		t.Fatal(err)
	}
	hasher := sha256.New()
	buffer := make([]byte, 1<<20)
	for off := int64(0); off < sealer.StoredSize(); off += int64(len(buffer)) {
		n, err := sealer.ReadStoredAt(buffer, off, sourceAt{source: source})
		if err != nil && !errors.Is(err, io.EOF) {
			t.Fatal(err)
		}
		hasher.Write(buffer[:n])
	}
	return [32]byte(hasher.Sum(nil))
}

func (w *world) newSource(path string, size int64, seed uint64) *stacktest.Source {
	source := stacktest.NewSource(path, size, seed, stacktest.GetStart().Add(-time.Hour))
	w.spy.Serve(source)
	return source
}

func (w *world) countCalls(procedure string) int { return w.c.Server.CountCalls(procedure) }

func TestUploadFile_SendsASmallFileInOneBodyThatOpensToTheFile(t *testing.T) {
	w := newWorld(t)
	source := w.newSource("Papers/Report.pdf", 100_000, 2)
	fileID := newFileID(t)

	result, err := w.use.Execute(t.Context(), w.input(source.GetPath(), source.GetStat(), fileID))

	if err != nil {
		t.Fatal(err)
	}
	if got := w.countCalls(syncv1connect.BlobServiceReserveBlobsProcedure); got != 1 {
		t.Errorf("reservations = %d, want 1", got)
	}
	if got := w.countCalls(syncv1connect.BlobServiceReserveMultipartBlobProcedure); got != 0 {
		t.Errorf("multipart reservations = %d, want none for a small file", got)
	}
	if kept := w.readEntries(t); len(kept) != 0 {
		t.Errorf("uploads.json holds %d entries, want none for a body sent in one request", len(kept))
	}
	if result.BlobSize == 0 || len(result.BlobID) == 0 {
		t.Errorf("result = %+v, want the blob and its size", result)
	}
	if blob := w.readUploadedBody(t); sha256.Sum256(blob) != result.BlobHash || uint64(len(blob)) != result.BlobSize {
		t.Error("the blob on the server is not the one the result names")
	} else if plain, err := blobcipher.NewCodec().Open(result.Key, [16]byte(fileID), blob); err != nil || !bytes.Equal(plain, source.GetBytes(0, source.GetStat().Size)) {
		t.Errorf("the blob opens to %d bytes (%v), want the file", len(plain), err)
	}
}

func (w *world) readUploadedBody(t *testing.T) []byte {
	t.Helper()
	return w.c.Server.ReadLastUploaded(t)
}

func TestUploadFile_SendsABigFileInPartsOfSixteenMiBAndKeepsItsKeySealed(t *testing.T) {
	w := newWorld(t)
	source := w.newSource("Videos/Trip.bin", bigSize, 1)
	fileID := newFileID(t)

	result, err := w.use.Execute(t.Context(), w.input(source.GetPath(), source.GetStat(), fileID))

	if err != nil {
		t.Fatal(err)
	}
	if got := w.countCalls(syncv1connect.BlobServiceReserveBlobsProcedure); got != 0 {
		t.Errorf("single reservations = %d, want none for a big file", got)
	}
	if got := w.countCalls(syncv1connect.BlobServiceReserveMultipartBlobProcedure); got != 1 {
		t.Errorf("multipart reservations = %d, want 1", got)
	}
	if got := w.countCalls(syncv1connect.BlobServiceCompleteMultipartBlobProcedure); got != 1 {
		t.Errorf("completions = %d, want 1", got)
	}
	parts := w.putParts(t)
	var sent int64
	for _, part := range parts {
		sent += part.Bytes
	}
	if got := countEach(parts); len(got) != 5 || got[1] != 1 || got[5] != 1 {
		t.Errorf("parts received = %v, want parts 1 to 5 once each", got)
	}
	if len(parts) != 5 || sent != checkedint.ClampUint64ToInt64(result.BlobSize) || result.BlobSize <= partSize*4 {
		t.Errorf("%d parts of %d bytes, stored size %d, want 5 parts that add up to it", len(parts), sent, result.BlobSize)
	}
	if got := w.spy.GetMaxRead(); got > host.MaxReadBytes {
		t.Errorf("the largest read asked for %d bytes, want at most %d", got, host.MaxReadBytes)
	}
	entries := w.readEntries(t)
	if len(entries) != 1 {
		t.Fatalf("uploads.json holds %d entries, want the one of the upload until its revision is committed", len(entries))
	}
	if want := getStoredHash(t, source, result.Key, fileID, entries[0].Salt); want != result.BlobHash {
		t.Error("the blob hash is not the hash of the stored bytes of the file under its key and salt")
	}
	if entries[0].PartsDone != 5 || entries[0].PartCount != 5 {
		t.Errorf("entry = %d of %d parts done, want 5 of 5", entries[0].PartsDone, entries[0].PartCount)
	}
}

func countEach(parts []stacktest.PartLogEntry) map[uint32]int {
	seen := map[uint32]int{}
	for _, part := range parts {
		seen[part.Part]++
	}
	return seen
}

func (w *world) breakAtPart(t *testing.T, source *stacktest.Source, fileID []byte, part int) transfer.UploadEntry {
	t.Helper()
	w.c.Network.GetWrites().RefuseUploadOfPart(part)
	if _, err := w.use.Execute(t.Context(), w.input(source.GetPath(), source.GetStat(), fileID)); err == nil {
		t.Fatalf("the upload went through a bucket that refuses part %d", part)
	}
	w.c.Network.GetWrites().RefuseUploadOfPart(0)
	kept := w.readEntries(t)
	if len(kept) != 1 {
		t.Fatalf("entries after the break = %+v, want the one upload", kept)
	}
	return kept[0]
}

func TestUploadFile_ContinuesAfterABreakAndSendsNoPartTwice(t *testing.T) {
	w := newWorld(t)
	source := w.newSource("Videos/Trip.bin", bigSize, 4)
	fileID := newFileID(t)
	kept := w.breakAtPart(t, source, fileID, 3)
	if kept.PartsDone != 2 {
		t.Fatalf("entry after the break = %+v, want the upload with 2 parts done", kept)
	}

	result, err := w.use.Execute(t.Context(), w.input(source.GetPath(), source.GetStat(), fileID))

	if err != nil {
		t.Fatal(err)
	}
	seen := countEach(w.putParts(t))
	if len(seen) != 5 {
		t.Errorf("parts received = %v, want parts 1 to 5", seen)
	}
	for number, times := range seen {
		if times != 1 {
			t.Errorf("part %d was received %d times, want once", number, times)
		}
	}
	if want := getStoredHash(t, source, result.Key, fileID, kept.Salt); want != result.BlobHash {
		t.Error("the hash after the break is not the hash of a file sent whole")
	}
	if got := w.countCalls(syncv1connect.BlobServiceReserveMultipartBlobProcedure); got != 1 {
		t.Errorf("multipart reservations = %d, want the one reservation kept over the break", got)
	}
}
