package upload

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/blobcipher"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/blobseal"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/digest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const (
	sealedFileSize = 65<<20 + 12345
	sealedPartSize = 16 << 20
)

// sealedUpload sends a big file through the real sealer and digests, and counts the bytes read from the host and
// the bytes hashed.
type sealedUpload struct {
	content []byte
	served  []byte
	stat    domain.FileStat
	fileID  []byte
	uploads *fakeUploads
	entries *fakeUploadEntries
	read    atomic.Int64
	hashed  atomic.Int64
	use     *UploadFile
}

func newSealedUpload(t *testing.T) *sealedUpload {
	t.Helper()
	content := make([]byte, sealedFileSize)
	if _, err := rand.Read(content); err != nil {
		t.Fatal(err)
	}
	cipher := blobseal.New()
	sealer, err := cipher.NewSealer([32]byte{}, [16]byte{}, [16]byte{}, sealedFileSize)
	if err != nil {
		t.Fatal(err)
	}
	stored := sealer.GetStoredSize()
	u := &sealedUpload{
		content: content, served: content, stat: domain.FileStat{Path: "Videos/Trip.bin", Size: sealedFileSize, Hash: note.Hash(content), ModTime: fixedTime()},
		fileID: unitFileID(30), entries: &fakeUploadEntries{},
		uploads: &fakeUploads{startOut: transfer.Upload{
			Vault: unitRemoteID(), Blob: []byte("blob"), PartSize: sealedPartSize, PartCount: int((stored + sealedPartSize - 1) / sealedPartSize),
		}},
	}
	transfers := &fakeTransfers{readFn: func(_ context.Context, _ string, start, length int64) (host.ByteRange, error) {
		u.read.Add(length)
		end := min(start+length, int64(len(u.served)))
		return host.ByteRange{Content: slices.Clone(u.served[start:end]), Stat: u.stat}, nil
	}}
	u.use = NewUploadFile(Deps{
		Uploads: u.uploads, Cipher: cipher, Entries: u.entries, Crypto: &fakeCrypto{}, Host: &fakeHost{transfers: transfers}, Random: rand.Reader,
		Digests: countingDigests{inner: digest.Sha256{}, hashed: &u.hashed}, Sent: nil,
	})
	return u
}

func (u *sealedUpload) execute(t *testing.T) (transfer.UploadResult, error) {
	t.Helper()
	return u.use.Execute(t.Context(), transfer.UploadInput{
		Vault: unitVaultID, RemoteID: unitRemoteID(), Path: u.stat.Path, Stat: u.stat, FileID: u.fileID, ParentRev: nil,
	})
}

func (u *sealedUpload) breakAtPart(t *testing.T, part int) transfer.UploadEntry {
	t.Helper()
	u.uploads.putErr, u.uploads.putErrPart = errors.New("the bucket refused the part"), part
	if _, err := u.execute(t); err == nil {
		t.Fatalf("the upload went through a bucket that refuses part %d", part)
	}
	u.uploads.putErr, u.uploads.putErrPart = nil, 0
	if len(u.entries.entries) != 1 {
		t.Fatalf("entries after the break = %d, want the one upload", len(u.entries.entries))
	}
	kept := u.entries.entries[0]
	u.uploads.resumeOut = u.uploads.startOut
	u.uploads.resumeOut.Done = nil
	for number := 1; number <= kept.PartsDone; number++ {
		u.uploads.resumeOut.Done = append(u.uploads.resumeOut.Done, number)
	}
	return kept
}

// getStored joins the last body sent for each part.
func (u *sealedUpload) getStored() []byte {
	bodies := map[int][]byte{}
	for _, put := range u.uploads.puts {
		bodies[put.number] = put.body
	}
	var stored []byte
	for number := 1; number <= u.uploads.startOut.PartCount; number++ {
		stored = append(stored, bodies[number]...)
	}
	return stored
}

func (u *sealedUpload) checkOpens(t *testing.T, result transfer.UploadResult) {
	t.Helper()
	stored := u.getStored()
	if sha256.Sum256(stored) != result.BlobHash {
		t.Error("the blob hash is not the hash of the parts sent")
	}
	reader, err := blobcipher.OpenStream(result.Key, [16]byte(u.fileID), bytes.NewReader(stored))
	if err != nil {
		t.Fatal(err)
	}
	if plain, err := io.ReadAll(reader); err != nil || !bytes.Equal(plain, u.content) {
		t.Errorf("the parts open to %d bytes (%v), want the file of %d bytes", len(plain), err, len(u.content))
	}
}

type countingDigests struct {
	inner  ports.Digests
	hashed *atomic.Int64
}

func (d countingDigests) Create() ports.Digest {
	return countingDigest{Digest: d.inner.Create(), hashed: d.hashed}
}

type countingDigest struct {
	ports.Digest
	hashed *atomic.Int64
}

func (d countingDigest) Write(p []byte) (int, error) {
	d.hashed.Add(int64(len(p)))
	return d.Digest.Write(p)
}

func TestUploadFile_ReadsAndHashesEachByteOfABigFileOnce(t *testing.T) {
	t.Parallel()
	u := newSealedUpload(t)

	result, err := u.execute(t)

	if err != nil {
		t.Fatal(err)
	}
	if got, want := u.read.Load(), int64(sealedFileSize)+1; got > want {
		t.Errorf("the upload read %d bytes, want at most %d: each byte of the file once and one byte for its last stat", got, want)
	}
	if got, want := u.hashed.Load(), int64(sealedFileSize)+checkedint.ClampUint64ToInt64(result.BlobSize); got != want {
		t.Errorf("the upload hashed %d bytes, want %d: each plain byte once and each stored byte once", got, want)
	}
	u.checkOpens(t, result)
}

func TestUploadFile_ReadsOnlyThePartsNotSentAfterABreak(t *testing.T) {
	t.Parallel()
	u := newSealedUpload(t)
	kept := u.breakAtPart(t, 3)
	u.read.Store(0)

	result, err := u.execute(t)

	if err != nil {
		t.Fatal(err)
	}
	if got, want := u.read.Load(), int64(sealedFileSize)-int64(kept.PartsDone)*sealedPartSize+2<<20; got > want {
		t.Errorf("the upload after the break read %d bytes, want at most %d: the file from the end of the %d parts kept", got, want, kept.PartsDone)
	}
	u.checkOpens(t, result)
}

func TestUploadFile_FailsWhenTheBytesOfABigFileChangeUnderTheSameStat(t *testing.T) {
	t.Parallel()
	u := newSealedUpload(t)
	u.served = slices.Clone(u.content)
	u.served[40<<20]++

	_, err := u.execute(t)

	if !errors.Is(err, ErrFileChanged) || u.uploads.finishCalls != 0 || len(u.entries.entries) != 0 {
		t.Errorf("error = %v, completions = %d, entries = %d, want ErrFileChanged and the upload dropped", err, u.uploads.finishCalls, len(u.entries.entries))
	}
}

func TestUploadFile_FailsWhenTheBytesKeptBeforeABreakChangedUnderTheSameStat(t *testing.T) {
	t.Parallel()
	u := newSealedUpload(t)
	kept := u.breakAtPart(t, 3)
	u.served = slices.Clone(u.content)
	u.served[kept.PartsDone*sealedPartSize-1<<20]++

	_, err := u.execute(t)

	if !errors.Is(err, ErrFileChanged) || u.uploads.finishCalls != 0 || len(u.entries.entries) != 0 {
		t.Errorf("error = %v, completions = %d, entries = %d, want ErrFileChanged and the upload dropped", err, u.uploads.finishCalls, len(u.entries.entries))
	}
}
