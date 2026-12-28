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
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/blobcipher"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/blobseal"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/digest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

func TestUploadFile_Forget(t *testing.T) {
	t.Parallel()
	idA := unitFileID(1)
	idB := unitFileID(2)
	sentinel := errors.New("store failure")

	t.Run("read error", func(t *testing.T) {
		t.Parallel()
		entries := &fakeUploadEntries{readErr: sentinel}
		u := NewUploadFile(Deps{Entries: entries})
		if err := u.Forget(t.Context(), unitVaultID, idA); !errors.Is(err, sentinel) {
			t.Fatalf("err = %v, want %v", err, sentinel)
		}
	})

	t.Run("missing file skips write", func(t *testing.T) {
		t.Parallel()
		entries := &fakeUploadEntries{entries: []transfer.UploadEntry{{FileID: idB}}}
		u := NewUploadFile(Deps{Entries: entries})
		if err := u.Forget(t.Context(), unitVaultID, idA); err != nil {
			t.Fatalf("err = %v, want nil", err)
		}
		if entries.writeCalls != 0 {
			t.Fatalf("writeCalls = %d, want 0", entries.writeCalls)
		}
	})

	t.Run("removes matching entry and preserves others", func(t *testing.T) {
		t.Parallel()
		entries := &fakeUploadEntries{entries: []transfer.UploadEntry{{FileID: idA}, {FileID: idB}}}
		u := NewUploadFile(Deps{Entries: entries})
		if err := u.Forget(t.Context(), unitVaultID, idA); err != nil {
			t.Fatalf("err = %v, want nil", err)
		}
		if entries.writeCalls != 1 || len(entries.entries) != 1 || !bytes.Equal(entries.entries[0].FileID, idB) {
			t.Fatalf("entries = %+v (writes=%d), want only idB", entries.entries, entries.writeCalls)
		}
	})

	t.Run("write error propagates", func(t *testing.T) {
		t.Parallel()
		entries := &fakeUploadEntries{entries: []transfer.UploadEntry{{FileID: idA}}, writeErr: sentinel}
		u := NewUploadFile(Deps{Entries: entries})
		if err := u.Forget(t.Context(), unitVaultID, idA); !errors.Is(err, sentinel) {
			t.Fatalf("err = %v, want %v", err, sentinel)
		}
	})
}

func TestPlainReader_ReadAtAndCheck(t *testing.T) {
	t.Parallel()
	baseTime := fixedTime()
	baseStat := domain.FileStat{Hash: "h1", Size: 10, ModTime: baseTime}
	data := []byte("0123456789")

	t.Run("reads across multiple partial chunks", func(t *testing.T) {
		t.Parallel()
		var starts []int64
		pr := &plainReader{
			stat: baseStat,
			size: int64(len(data)),
			read: func(start, length int64) (host.ByteRange, error) {
				starts = append(starts, start)
				end := min(start+min(length, 3), int64(len(data)))
				return host.ByteRange{Content: data[start:end], Stat: baseStat}, nil
			},
		}
		buf := make([]byte, 8)
		n, err := pr.ReadAt(buf, 1)
		if err != nil || n != 8 || string(buf) != "12345678" {
			t.Fatalf("got (%d, %q, %v), want (8, 12345678, nil)", n, buf, err)
		}
		if !slices.Equal(starts, []int64{1, 4, 7}) {
			t.Fatalf("starts = %v, want [1 4 7]", starts)
		}
	})

	t.Run("caps single read at MaxReadBytes", func(t *testing.T) {
		t.Parallel()
		totalSize := int64(host.MaxReadBytes) + 12
		stat := domain.FileStat{Hash: "h-big", Size: totalSize, ModTime: baseTime}
		var lengths []int64
		pr := &plainReader{
			stat: stat,
			size: totalSize,
			read: func(_, length int64) (host.ByteRange, error) {
				lengths = append(lengths, length)
				return host.ByteRange{Content: make([]byte, length), Stat: stat}, nil
			},
		}
		buf := make([]byte, totalSize)
		n, err := pr.ReadAt(buf, 0)
		if err != nil || int64(n) != totalSize {
			t.Fatalf("got (%d, %v), want (%d, nil)", n, err, totalSize)
		}
		if !slices.Equal(lengths, []int64{host.MaxReadBytes, 12}) {
			t.Fatalf("lengths = %v, want [%d 12]", lengths, host.MaxReadBytes)
		}
	})

	t.Run("returns io.EOF when buffer extends past file size", func(t *testing.T) {
		t.Parallel()
		pr := &plainReader{
			stat: baseStat,
			size: int64(len(data)),
			read: func(start, length int64) (host.ByteRange, error) {
				end := min(start+length, int64(len(data)))
				return host.ByteRange{Content: data[start:end], Stat: baseStat}, nil
			},
		}
		buf := make([]byte, 6)
		n, err := pr.ReadAt(buf, 7)
		if !errors.Is(err, io.EOF) || n != 3 || string(buf[:n]) != "789" {
			t.Fatalf("got (%d, %q, %v), want (3, 789, io.EOF)", n, buf[:n], err)
		}
	})

	t.Run("returns ErrUnexpectedEOF on empty content before size", func(t *testing.T) {
		t.Parallel()
		pr := &plainReader{
			stat: baseStat,
			size: int64(len(data)),
			read: func(_, _ int64) (host.ByteRange, error) {
				return host.ByteRange{Content: nil, Stat: baseStat}, nil
			},
		}
		n, err := pr.ReadAt(make([]byte, 4), 0)
		if !errors.Is(err, io.ErrUnexpectedEOF) || n != 0 {
			t.Fatalf("got (%d, %v), want (0, io.ErrUnexpectedEOF)", n, err)
		}
	})

	t.Run("propagates read error", func(t *testing.T) {
		t.Parallel()
		sentinel := errors.New("disk read failed")
		pr := &plainReader{
			stat: baseStat,
			size: int64(len(data)),
			read: func(_, _ int64) (host.ByteRange, error) { return host.ByteRange{}, sentinel },
		}
		_, err := pr.ReadAt(make([]byte, 4), 0)
		if !errors.Is(err, sentinel) {
			t.Fatalf("err = %v, want %v", err, sentinel)
		}
	})

	t.Run("detects change on hash, size, or modtime", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name string
			stat domain.FileStat
		}{
			{"hash", domain.FileStat{Hash: "other", Size: baseStat.Size, ModTime: baseStat.ModTime}},
			{"size", domain.FileStat{Hash: baseStat.Hash, Size: baseStat.Size + 1, ModTime: baseStat.ModTime}},
			{"mtime", domain.FileStat{Hash: baseStat.Hash, Size: baseStat.Size, ModTime: baseStat.ModTime.Add(time.Second)}},
		}
		for _, tc := range cases {
			pr := &plainReader{
				stat: baseStat,
				size: int64(len(data)),
				read: func(_, _ int64) (host.ByteRange, error) {
					return host.ByteRange{Content: []byte("0"), Stat: tc.stat}, nil
				},
			}
			if _, err := pr.ReadAt(make([]byte, 1), 0); !errors.Is(err, ErrFileChanged) {
				t.Errorf("%s ReadAt err = %v, want ErrFileChanged", tc.name, err)
			}
			if err := pr.check(); !errors.Is(err, ErrFileChanged) {
				t.Errorf("%s check err = %v, want ErrFileChanged", tc.name, err)
			}
		}
	})

	t.Run("same instant in different timezone is unchanged", func(t *testing.T) {
		t.Parallel()
		zone := time.FixedZone("UTC+2", 2*3600)
		sameInstant := domain.FileStat{Hash: baseStat.Hash, Size: baseStat.Size, ModTime: baseStat.ModTime.In(zone)}
		pr := &plainReader{
			stat: baseStat,
			size: int64(len(data)),
			read: func(_, _ int64) (host.ByteRange, error) {
				return host.ByteRange{Content: []byte("0"), Stat: sameInstant}, nil
			},
		}
		if err := pr.check(); err != nil {
			t.Fatalf("check err = %v, want nil", err)
		}
	})

	t.Run("check propagates read error", func(t *testing.T) {
		t.Parallel()
		sentinel := errors.New("stat failed")
		pr := &plainReader{
			stat: baseStat,
			size: int64(len(data)),
			read: func(_, _ int64) (host.ByteRange, error) { return host.ByteRange{}, sentinel },
		}
		if err := pr.check(); !errors.Is(err, sentinel) {
			t.Fatalf("check err = %v, want %v", err, sentinel)
		}
	})
}

type funcReaderAt func(p []byte, off int64) (int, error)

func (f funcReaderAt) ReadAt(p []byte, off int64) (int, error) { return f(p, off) }

func TestHelpers_ReadAllIsBigIsText(t *testing.T) {
	t.Parallel()
	if isBig(note.BigFileLimit) {
		t.Errorf("isBig(BigFileLimit) = true, want false")
	}
	if !isBig(note.BigFileLimit + 1) {
		t.Errorf("isBig(BigFileLimit+1) = false, want true")
	}
	if !isText("notes/a.md") || !isText("data.txt") || isText("photo.png") {
		t.Errorf("isText classification mismatch")
	}

	got, err := readAll(funcReaderAt(func(p []byte, _ int64) (int, error) {
		return copy(p, "hello"), io.EOF
	}), 5)
	if err != nil || string(got) != "hello" {
		t.Fatalf("readAll exact EOF got (%q, %v), want (hello, nil)", got, err)
	}

	if _, err := readAll(funcReaderAt(func(p []byte, _ int64) (int, error) {
		return copy(p, "hi"), io.EOF
	}), 5); !errors.Is(err, io.EOF) {
		t.Fatalf("readAll short EOF err = %v, want io.EOF", err)
	}

	sentinel := errors.New("read failed")
	if _, err := readAll(funcReaderAt(func(p []byte, _ int64) (int, error) {
		return copy(p, "hello"), sentinel
	}), 5); !errors.Is(err, sentinel) {
		t.Fatalf("readAll non-EOF err = %v, want %v", err, sentinel)
	}
}

func newStoredEntry(id byte, path string, parent []byte) transfer.UploadEntry {
	return transfer.UploadEntry{FileID: unitFileID(id), Path: path, ParentRev: parent, BlobID: []byte{id}, PartSize: 100, PartCount: 3}
}

func getFileIDs(entries []transfer.UploadEntry) [][]byte {
	ids := make([][]byte, len(entries))
	for i, e := range entries {
		ids[i] = e.FileID
	}
	return ids
}

func TestUploadFile_FindsTheNewFileOfThePath(t *testing.T) {
	t.Parallel()
	entries := &fakeUploadEntries{entries: []transfer.UploadEntry{
		newStoredEntry(1, "Notes/Other.md", nil),
		newStoredEntry(2, "Notes/Plan.md", []byte("rev")),
		newStoredEntry(3, "Notes/Plan.md", nil),
	}}

	got, err := NewUploadFile(Deps{Entries: entries}).FindNewFileID(t.Context(), unitVaultID, "Notes/Plan.md")

	if err != nil || !bytes.Equal(got, unitFileID(3)) {
		t.Errorf("FindNewFileID = %x, %v, want the file never committed at the path", got, err)
	}
}

func TestUploadFile_ReturnsTheFailureToReadTheStoredUploads(t *testing.T) {
	t.Parallel()
	rejected := errors.New("the entries cannot be read")
	use := NewUploadFile(Deps{Entries: &fakeUploadEntries{readErr: rejected}, Uploads: &fakeUploads{}})

	if _, err := use.FindNewFileID(t.Context(), unitVaultID, "Notes/Plan.md"); !errors.Is(err, rejected) {
		t.Errorf("FindNewFileID = %v, want the failure to read", err)
	}
	if err := use.Drop(t.Context(), unitVaultID, unitRemoteID(), unitFileID(1)); !errors.Is(err, rejected) {
		t.Errorf("Drop = %v, want the failure to read", err)
	}
	if err := use.DropNewFiles(t.Context(), unitVaultID, unitRemoteID(), nil); !errors.Is(err, rejected) {
		t.Errorf("DropNewFiles = %v, want the failure to read", err)
	}
}

func TestUploadFile_DropsTheUploadOfTheFileOnly(t *testing.T) {
	t.Parallel()
	entries := &fakeUploadEntries{entries: []transfer.UploadEntry{newStoredEntry(1, "a.md", nil), newStoredEntry(2, "b.md", nil)}}
	uploads := &fakeUploads{}

	if err := NewUploadFile(Deps{Entries: entries, Uploads: uploads}).Drop(t.Context(), unitVaultID, unitRemoteID(), unitFileID(2)); err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(uploads.lastAbortedBlob, []byte{2}) || len(entries.entries) != 1 || !bytes.Equal(entries.entries[0].FileID, unitFileID(1)) {
		t.Errorf("aborted %x and stored %x, want blob 2 aborted and the upload of file 1 stored", uploads.lastAbortedBlob, getFileIDs(entries.entries))
	}
}

func TestUploadFile_DropsNothingForAFileWithNoStoredUpload(t *testing.T) {
	t.Parallel()
	entries := &fakeUploadEntries{entries: []transfer.UploadEntry{newStoredEntry(1, "a.md", nil)}}
	uploads := &fakeUploads{}

	if err := NewUploadFile(Deps{Entries: entries, Uploads: uploads}).Drop(t.Context(), unitVaultID, unitRemoteID(), unitFileID(9)); err != nil {
		t.Fatal(err)
	}

	if uploads.abortCalls != 0 || entries.writeCalls != 0 {
		t.Errorf("aborts = %d and writes = %d, want none", uploads.abortCalls, entries.writeCalls)
	}
}

func TestUploadFile_KeepsTheUploadWhoseAbortFailed(t *testing.T) {
	t.Parallel()
	entries := &fakeUploadEntries{entries: []transfer.UploadEntry{newStoredEntry(1, "a.md", nil)}}
	uploads := &fakeUploads{abortErr: errors.New("the server rejected the abort")}

	err := NewUploadFile(Deps{Entries: entries, Uploads: uploads}).Drop(t.Context(), unitVaultID, unitRemoteID(), unitFileID(1))

	if !errors.Is(err, uploads.abortErr) || len(entries.entries) != 1 {
		t.Errorf("Drop = %v with %d entries, want the rejected abort and the upload stored", err, len(entries.entries))
	}
}

func TestUploadFile_DropsAnUploadMissingOnTheServer(t *testing.T) {
	t.Parallel()
	entries := &fakeUploadEntries{entries: []transfer.UploadEntry{newStoredEntry(1, "a.md", nil)}}
	uploads := &fakeUploads{abortErr: transfer.ErrUploadGone}

	err := NewUploadFile(Deps{Entries: entries, Uploads: uploads}).Drop(t.Context(), unitVaultID, unitRemoteID(), unitFileID(1))

	if err != nil || len(entries.entries) != 0 {
		t.Errorf("Drop = %v with %d entries, want the upload dropped", err, len(entries.entries))
	}
}

func TestUploadFile_DropsTheNewFilesWhosePathHasARecord(t *testing.T) {
	t.Parallel()
	entries := &fakeUploadEntries{entries: []transfer.UploadEntry{
		newStoredEntry(1, "committed.md", []byte{9}),
		newStoredEntry(2, "unrecorded.md", nil),
		newStoredEntry(3, "recorded.md", nil),
		newStoredEntry(4, "replaced.md", nil),
		newStoredEntry(5, "rejected.md", nil),
	}}
	rejected := errors.New("the server rejected the abort")
	uploads := &abortErrors{fakeUploads: &fakeUploads{}, rejected: map[byte]error{5: rejected}}
	records := []transfer.FileRecord{
		{Path: "recorded.md", FileID: unitFileID(3)},
		{Path: "committed.md", FileID: unitFileID(8)},
		{Path: "replaced.md", FileID: unitFileID(7)},
		{Path: "rejected.md", FileID: unitFileID(6)},
	}

	err := NewUploadFile(Deps{Entries: entries, Uploads: uploads}).DropNewFiles(t.Context(), unitVaultID, unitRemoteID(), records)

	if !errors.Is(err, rejected) {
		t.Errorf("DropNewFiles = %v, want the rejected abort", err)
	}
	if got := getFileIDs(entries.entries); len(got) != 3 || !bytes.Equal(got[0], unitFileID(1)) || !bytes.Equal(got[1], unitFileID(2)) || !bytes.Equal(got[2], unitFileID(5)) {
		t.Errorf("stored uploads = %x, want those of files 1, 2 and 5", got)
	}
	if !bytes.Equal(bytes.Join(uploads.aborted, nil), []byte{4, 5}) {
		t.Errorf("aborted blobs = %v, want 4 and 5", uploads.aborted)
	}
}

func TestUploadFile_WritesNoUploadsWhenNoNewFileIsDropped(t *testing.T) {
	t.Parallel()
	entries := &fakeUploadEntries{entries: []transfer.UploadEntry{newStoredEntry(1, "a.md", nil)}}

	err := NewUploadFile(Deps{Entries: entries, Uploads: &fakeUploads{}}).DropNewFiles(t.Context(), unitVaultID, unitRemoteID(), nil)

	if err != nil || entries.writeCalls != 0 {
		t.Errorf("DropNewFiles = %v after %d writes, want no write", err, entries.writeCalls)
	}
}

// abortErrors rejects the abort of the blobs it names and keeps the blobs of every abort.
type abortErrors struct {
	*fakeUploads
	rejected map[byte]error
	aborted  [][]byte
}

func (u *abortErrors) Abort(_ context.Context, up transfer.Upload) error {
	u.aborted = append(u.aborted, up.Blob)
	return u.rejected[up.Blob[0]]
}

func TestPlainReader_ReturnsTheBytesReadBeforeAFailure(t *testing.T) {
	t.Parallel()
	stat := domain.FileStat{Hash: "h1", Size: 10, ModTime: fixedTime()}
	data := []byte("0123456789")
	for _, tc := range []struct {
		name   string
		second func(start int64) (host.ByteRange, error)
		want   error
	}{
		{name: "a failed read", second: func(int64) (host.ByteRange, error) { return host.ByteRange{}, errFailedRead }, want: errFailedRead},
		{name: "a changed stat", second: func(start int64) (host.ByteRange, error) {
			return host.ByteRange{Content: data[start:], Stat: domain.FileStat{Hash: "h2", Size: 10, ModTime: fixedTime()}}, nil
		}, want: ErrFileChanged},
		{name: "no bytes", second: func(int64) (host.ByteRange, error) { return host.ByteRange{Content: nil, Stat: stat}, nil }, want: io.ErrUnexpectedEOF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			reads := 0
			pr := &plainReader{stat: stat, size: 10, read: func(start, _ int64) (host.ByteRange, error) {
				reads++
				if reads == 1 {
					return host.ByteRange{Content: data[start : start+3], Stat: stat}, nil
				}
				return tc.second(start)
			}}

			n, err := pr.ReadAt(make([]byte, 8), 0)

			if n != 3 || !errors.Is(err, tc.want) {
				t.Errorf("ReadAt = %d, %v, want the 3 bytes read and %v", n, err, tc.want)
			}
		})
	}
}

var errFailedRead = errors.New("the file cannot be read")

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

func (u *sealedUpload) joinParts() []byte {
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
	stored := u.joinParts()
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

func TestUploadFile_FailsWhenTheBytesOfABigFileChangeWithTheSameStat(t *testing.T) {
	t.Parallel()
	u := newSealedUpload(t)
	u.served = slices.Clone(u.content)
	u.served[40<<20]++

	_, err := u.execute(t)

	if !errors.Is(err, ErrFileChanged) || u.uploads.finishCalls != 0 || len(u.entries.entries) != 0 {
		t.Errorf("error = %v, completions = %d, entries = %d, want ErrFileChanged and the upload dropped", err, u.uploads.finishCalls, len(u.entries.entries))
	}
}

func TestUploadFile_FailsWhenTheBytesSentBeforeABreakChangeWithTheSameStat(t *testing.T) {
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

func TestUploadFile_CountsOnlyAPositiveCountOfSentBytes(t *testing.T) {
	t.Parallel()
	sent := &flightLog{}
	use := NewUploadFile(Deps{Sent: sent})

	use.AddSentBytes(unitVaultID, 1)
	use.AddSentBytes(unitVaultID, 0)
	use.AddSentBytes(unitVaultID, -5)
	NewUploadFile(Deps{}).AddSentBytes(unitVaultID, 3)

	if sent.sent != 1 || len(sent.events) != 1 {
		t.Errorf("counted bytes = %d in %d counts, want 1 in one count", sent.sent, len(sent.events))
	}
}
