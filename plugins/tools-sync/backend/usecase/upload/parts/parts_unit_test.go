package parts

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const unitVaultID domain.VaultID = "unit-vault"

type fakeStoredBlob struct {
	storedSize int64
	readFn     func(p []byte, offset int64, plain io.ReaderAt) (int, error)
}

func (f *fakeStoredBlob) GetStoredSize() int64 { return f.storedSize }

func (f *fakeStoredBlob) ReadStoredAt(p []byte, offset int64, plain io.ReaderAt) (int, error) {
	if f.readFn != nil {
		return f.readFn(p, offset, plain)
	}
	return plain.ReadAt(p, offset)
}

type fakeBlobEncoder struct {
	saltErr          error
	sealer           ports.StoredBlob
	sealerErr        error
	sealErr          error
	sealCalls        int
	lastCompressible bool
	lastSealKey      [32]byte
	lastSealFileID   [16]byte
	lastSealPlain    []byte
}

func (f *fakeBlobEncoder) Seal(_ io.Reader, key [32]byte, fileID [16]byte, plain []byte, isCompressible bool) ([]byte, error) {
	f.sealCalls++
	f.lastSealKey = key
	f.lastSealFileID = fileID
	f.lastSealPlain = slices.Clone(plain)
	f.lastCompressible = isCompressible
	if f.sealErr != nil {
		return nil, f.sealErr
	}
	return slices.Concat([]byte("sealed:"), plain), nil
}

func (f *fakeBlobEncoder) GenerateSalt(random io.Reader) ([16]byte, error) {
	if f.saltErr != nil {
		return [16]byte{}, f.saltErr
	}
	var out [16]byte
	if _, err := io.ReadFull(random, out[:]); err != nil {
		return [16]byte{}, err
	}
	return out, nil
}

func (f *fakeBlobEncoder) NewSealer(_ [32]byte, _, _ [16]byte, plainSize int64) (ports.StoredBlob, error) {
	if f.sealerErr != nil {
		return nil, f.sealerErr
	}
	if f.sealer != nil {
		return f.sealer, nil
	}
	return &fakeStoredBlob{storedSize: plainSize}, nil
}

type recordedPut struct {
	number int
	body   []byte
	blob   []byte
}

type fakeUploads struct {
	startOut        transfer.Upload
	startErr        error
	startCalls      int
	lastStartVault  []byte
	lastStartSize   int64
	resumeOut       transfer.Upload
	resumeErr       error
	resumeCalls     int
	lastResumeBlob  []byte
	putErr          error
	putErrAt        int
	puts            []recordedPut
	finishErr       error
	finishCalls     int
	abortErr        error
	abortCalls      int
	lastAbortedBlob []byte
}

func (f *fakeUploads) Start(_ context.Context, vault []byte, storedSize int64) (transfer.Upload, error) {
	f.startCalls++
	f.lastStartVault = slices.Clone(vault)
	f.lastStartSize = storedSize
	if f.startErr != nil {
		return transfer.Upload{}, f.startErr
	}
	return f.startOut, nil
}

func (f *fakeUploads) Resume(_ context.Context, _, blob []byte) (transfer.Upload, error) {
	f.resumeCalls++
	f.lastResumeBlob = slices.Clone(blob)
	if f.resumeErr != nil {
		return transfer.Upload{}, f.resumeErr
	}
	return f.resumeOut, nil
}

func (f *fakeUploads) PutPart(_ context.Context, up transfer.Upload, number int, body []byte) error {
	call := len(f.puts) + 1
	f.puts = append(f.puts, recordedPut{number: number, body: slices.Clone(body), blob: slices.Clone(up.Blob)})
	if f.putErr != nil && (f.putErrAt == 0 || call == f.putErrAt) {
		return f.putErr
	}
	return nil
}

func (f *fakeUploads) Finish(_ context.Context, _ transfer.Upload) error {
	f.finishCalls++
	return f.finishErr
}

func (f *fakeUploads) Abort(_ context.Context, up transfer.Upload) error {
	f.abortCalls++
	f.lastAbortedBlob = slices.Clone(up.Blob)
	return f.abortErr
}

type fakeUploadEntries struct {
	entries    []transfer.UploadEntry
	readErr    error
	readErrAt  int
	readCalls  int
	writeErr   error
	writeErrAt int
	writeCalls int
}

func (f *fakeUploadEntries) ReadUploads(_ context.Context, _ domain.VaultID) ([]transfer.UploadEntry, error) {
	f.readCalls++
	if f.readErr != nil && (f.readErrAt == 0 || f.readCalls == f.readErrAt) {
		return nil, f.readErr
	}
	return slices.Clone(f.entries), nil
}

func (f *fakeUploadEntries) WriteUploads(_ context.Context, _ domain.VaultID, entries []transfer.UploadEntry) error {
	f.writeCalls++
	if f.writeErr != nil && (f.writeErrAt == 0 || f.writeCalls == f.writeErrAt) {
		return f.writeErr
	}
	f.entries = slices.Clone(entries)
	return nil
}

type fakeCrypto struct {
	sealErr     error
	openErr     error
	lastSealCtx []byte
	lastOpenCtx []byte
}

func (f *fakeCrypto) SealData(_ context.Context, dataContext, plain []byte) ([]byte, error) {
	f.lastSealCtx = slices.Clone(dataContext)
	if f.sealErr != nil {
		return nil, f.sealErr
	}
	return slices.Concat([]byte("S:"), dataContext, []byte("|"), plain), nil
}

func (f *fakeCrypto) OpenData(_ context.Context, dataContext, sealed []byte) ([]byte, error) {
	f.lastOpenCtx = slices.Clone(dataContext)
	if f.openErr != nil {
		return nil, f.openErr
	}
	prefix := slices.Concat([]byte("S:"), dataContext, []byte("|"))
	if !bytes.HasPrefix(sealed, prefix) {
		return nil, errors.New("unexpected crypto context")
	}
	return slices.Clone(sealed[len(prefix):]), nil
}

type fakeDigest struct {
	buf          []byte
	writeErr     error
	saveErr      error
	restoreErr   error
	saveCalls    int
	restoreCalls int
}

func (d *fakeDigest) Write(p []byte) (int, error) {
	if d.writeErr != nil {
		return 0, d.writeErr
	}
	d.buf = append(d.buf, p...)
	return len(p), nil
}

func (d *fakeDigest) Sum() []byte {
	sum := sha256.Sum256(d.buf)
	return sum[:]
}

func (d *fakeDigest) Save() ([]byte, error) {
	d.saveCalls++
	if d.saveErr != nil {
		return nil, d.saveErr
	}
	return slices.Clone(d.buf), nil
}

func (d *fakeDigest) Restore(state []byte) error {
	d.restoreCalls++
	if d.restoreErr != nil {
		return d.restoreErr
	}
	d.buf = slices.Clone(state)
	return nil
}

type fakeDigests struct {
	next *fakeDigest
}

func (f *fakeDigests) Create() ports.Digest {
	if f.next != nil {
		return f.next
	}
	return &fakeDigest{}
}


func fixedTime() time.Time {
	return time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
}

func unitFileID(seed byte) []byte {
	id := make([]byte, 16)
	for i := range id {
		id[i] = seed + byte(i)
	}
	return id
}

func unitRemoteID() []byte {
	return []byte{0xaa, 0xbb, 0xcc, 0xdd}
}

func memoryRead(data []byte, stat domain.FileStat) func(start, length int64) (host.ByteRange, error) {
	return func(start, length int64) (host.ByteRange, error) {
		if start >= int64(len(data)) {
			return host.ByteRange{Content: nil, Stat: stat}, nil
		}
		end := min(start+length, int64(len(data)))
		return host.ByteRange{Content: slices.Clone(data[start:end]), Stat: stat}, nil
	}
}

func TestPlainReader_ReadAtAndCheck(t *testing.T) {
	t.Parallel()
	baseTime := fixedTime()
	baseStat := domain.FileStat{Hash: "h1", Size: 10, ModTime: baseTime}
	data := []byte("0123456789")

	t.Run("reads across multiple partial chunks", func(t *testing.T) {
		t.Parallel()
		var starts []int64
		pr := &PlainFile{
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
		pr := &PlainFile{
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
		pr := &PlainFile{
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
		pr := &PlainFile{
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
		pr := &PlainFile{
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
			pr := &PlainFile{
				stat: baseStat,
				size: int64(len(data)),
				read: func(_, _ int64) (host.ByteRange, error) {
					return host.ByteRange{Content: []byte("0"), Stat: tc.stat}, nil
				},
			}
			if _, err := pr.ReadAt(make([]byte, 1), 0); !errors.Is(err, ErrFileChanged) {
				t.Errorf("%s ReadAt err = %v, want ErrFileChanged", tc.name, err)
			}
			if err := pr.Check(); !errors.Is(err, ErrFileChanged) {
				t.Errorf("%s check err = %v, want ErrFileChanged", tc.name, err)
			}
		}
	})

	t.Run("same instant in different timezone is unchanged", func(t *testing.T) {
		t.Parallel()
		zone := time.FixedZone("UTC+2", 2*3600)
		sameInstant := domain.FileStat{Hash: baseStat.Hash, Size: baseStat.Size, ModTime: baseStat.ModTime.In(zone)}
		pr := &PlainFile{
			stat: baseStat,
			size: int64(len(data)),
			read: func(_, _ int64) (host.ByteRange, error) {
				return host.ByteRange{Content: []byte("0"), Stat: sameInstant}, nil
			},
		}
		if err := pr.Check(); err != nil {
			t.Fatalf("check err = %v, want nil", err)
		}
	})

	t.Run("check propagates read error", func(t *testing.T) {
		t.Parallel()
		sentinel := errors.New("stat failed")
		pr := &PlainFile{
			stat: baseStat,
			size: int64(len(data)),
			read: func(_, _ int64) (host.ByteRange, error) { return host.ByteRange{}, sentinel },
		}
		if err := pr.Check(); !errors.Is(err, sentinel) {
			t.Fatalf("check err = %v, want %v", err, sentinel)
		}
	})
}

func TestSendParts_StartResumeAndErrors(t *testing.T) {
	t.Parallel()
	// Stored bytes are 250 bytes across 3 parts of sizes 100, 100, 50.
	stored := make([]byte, 250)
	for i := range stored {
		stored[i] = byte(i%251 + 1)
	}
	stat := domain.FileStat{Hash: note.Hash(stored), Size: int64(len(stored)), ModTime: fixedTime()}
	fileID := unitFileID(20)
	otherID := unitFileID(99)
	remote := unitRemoteID()
	parentRev := []byte("rev-parent")

	newBigRun := func(t *testing.T) (*run, *fakeUploads, *fakeBlobEncoder, *fakeUploadEntries, *fakeCrypto, *fakeDigest) {
		t.Helper()
		uploads := &fakeUploads{
			startOut: transfer.Upload{Vault: remote, Blob: []byte("blob-1"), PartSize: 100, PartCount: 3},
		}
		sealer := &fakeStoredBlob{
			storedSize: int64(len(stored)),
			readFn: func(p []byte, offset int64, plain io.ReaderAt) (int, error) {
				return plain.ReadAt(p, offset)
			},
		}
		cipher := &fakeBlobEncoder{sealer: sealer}
		entries := &fakeUploadEntries{}
		crypto := &fakeCrypto{}
		digest := &fakeDigest{}
		in := transfer.UploadInput{Vault: unitVaultID, RemoteID: remote, Path: "video.mp4", Stat: stat, FileID: fileID, ParentRev: parentRev}
		r := &run{
			deps:  Deps{Uploads: uploads, Cipher: cipher, Entries: entries, Crypto: crypto, Digests: &fakeDigests{next: digest}},
			in:    in,
			plain: NewPlainFile(memoryRead(stored, stat), stat),
		}
		return r, uploads, cipher, entries, crypto, digest
	}

	t.Run("aborts when the bytes differ from the stat", func(t *testing.T) {
		r, uploads, _, entries, _, _ := newBigRun(t)
		r.plain.read = func(start, length int64) (host.ByteRange, error) {
			b := slices.Clone(stored[start:min(start+length, int64(len(stored)))])
			if start == 0 {
				b[0]++
			}
			return host.ByteRange{Content: b, Stat: stat}, nil
		}
		_, err := r.sendParts(t.Context(), [32]byte{1}, [16]byte{2})
		if !errors.Is(err, ErrFileChanged) || uploads.finishCalls != 0 || uploads.abortCalls != 1 || len(entries.entries) != 0 {
			t.Fatalf("upload error = %v, completions = %d, aborts = %d, entries = %d", err, uploads.finishCalls, uploads.abortCalls, len(entries.entries))
		}
	})
	t.Run("rejects changed bytes when resuming an unchanged stat", func(t *testing.T) {
		r, uploads, _, entries, _, _ := newBigRun(t)
		uploads.putErr = errors.New("offline")
		uploads.putErrAt = 2
		if _, err := r.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); err == nil || len(entries.entries) != 1 {
			t.Fatalf("could not interrupt multipart upload: %v", err)
		}
		uploads.resumeOut = uploads.startOut
		uploads.resumeOut.Done = []int{1}
		uploads.putErr = nil
		r.plain.read = func(start, length int64) (host.ByteRange, error) {
			b := slices.Clone(stored[start:min(start+length, int64(len(stored)))])
			if start == 0 {
				b[0]++
			}
			return host.ByteRange{Content: b, Stat: stat}, nil
		}
		_, err := r.sendParts(t.Context(), [32]byte{3}, [16]byte{4})
		if !errors.Is(err, ErrFileChanged) || uploads.abortCalls != 1 || uploads.finishCalls != 0 {
			t.Fatalf("resume error = %v, aborts = %d, completions = %d", err, uploads.abortCalls, uploads.finishCalls)
		}
	})
	t.Run("restarts an upload from a previous format with a fresh key", func(t *testing.T) {
		r, uploads, _, entries, _, _ := newBigRun(t)
		uploads.putErr = errors.New("offline")
		uploads.putErrAt = 2
		if _, err := r.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); err == nil || len(entries.entries) != 1 {
			t.Fatalf("could not interrupt multipart upload: %v", err)
		}
		entries.entries[0].Version = 0
		uploads.resumeOut = uploads.startOut
		uploads.putErr = nil
		result, err := r.sendParts(t.Context(), [32]byte{3}, [16]byte{4})
		if err != nil || result.Key != [32]byte{3} || uploads.startCalls != 2 || uploads.abortCalls != 1 {
			t.Fatalf("restart error = %v, reservations = %d, aborts = %d", err, uploads.startCalls, uploads.abortCalls)
		}
	})
	t.Run("fresh multipart upload sends 100, 100, 50 byte parts and hashes all", func(t *testing.T) {
		t.Parallel()
		r, uploads, _, entries, crypto, digest := newBigRun(t)
		entries.entries = []transfer.UploadEntry{{FileID: otherID, Path: "other.bin"}}
		var key [32]byte
		key[0] = 0x42
		var salt [16]byte
		salt[0] = 0x11

		res, err := r.sendParts(t.Context(), key, salt)
		if err != nil {
			t.Fatalf("sendParts err = %v", err)
		}
		if len(uploads.puts) != 3 || digest.saveCalls != 3 {
			t.Fatalf("puts=%d saveCalls=%d, want 3 and 3", len(uploads.puts), digest.saveCalls)
		}
		if uploads.puts[0].number != 1 || len(uploads.puts[0].body) != 100 || !bytes.Equal(uploads.puts[0].body, stored[0:100]) {
			t.Errorf("part 1 mismatch: number=%d len=%d", uploads.puts[0].number, len(uploads.puts[0].body))
		}
		if uploads.puts[1].number != 2 || len(uploads.puts[1].body) != 100 || !bytes.Equal(uploads.puts[1].body, stored[100:200]) {
			t.Errorf("part 2 mismatch: number=%d len=%d", uploads.puts[1].number, len(uploads.puts[1].body))
		}
		if uploads.puts[2].number != 3 || len(uploads.puts[2].body) != 50 || !bytes.Equal(uploads.puts[2].body, stored[200:250]) {
			t.Errorf("part 3 mismatch: number=%d len=%d", uploads.puts[2].number, len(uploads.puts[2].body))
		}
		if res.BlobHash != sha256.Sum256(stored) || res.BlobSize != 250 || res.Key != key || !bytes.Equal(res.BlobID, []byte("blob-1")) {
			t.Errorf("res = %+v, mismatch", res)
		}
		wantCtx := slices.Concat([]byte(keyContext), remote, fileID)
		if !bytes.Equal(crypto.lastSealCtx, wantCtx) {
			t.Errorf("sealCtx = %x, want %x", crypto.lastSealCtx, wantCtx)
		}
		if len(entries.entries) != 2 {
			t.Fatalf("entries len = %d, want 2 (other + current)", len(entries.entries))
		}
		saved := entries.entries[1]
		if saved.PartsDone != 3 || saved.PartSize != 100 || saved.PartCount != 3 || saved.StoredSize != 250 || !bytes.Equal(saved.ParentRev, parentRev) {
			t.Errorf("saved entry = %+v", saved)
		}
	})

	t.Run("resumes from saved hash state when PartsDone <= held", func(t *testing.T) {
		t.Parallel()
		r, uploads, _, entries, crypto, digest := newBigRun(t)
		var key [32]byte
		key[0] = 0x77
		var salt [16]byte
		salt[0] = 0x22
		sealedKey, err := crypto.SealData(t.Context(), r.getKeyContext(), key[:])
		if err != nil {
			t.Fatal(err)
		}
		entries.entries = []transfer.UploadEntry{{
			FileID:          fileID,
			Path:            "video.mp4",
			PlainSize:       stat.Size,
			Version:         uploadVersion,
			PlainHash:       stat.Hash,
			MTime:           stat.ModTime.UnixNano(),
			BlobID:          []byte("blob-resumed"),
			PartSize:        100,
			PartCount:       3,
			StoredSize:      250,
			Salt:            salt[:],
			SealedKey:       sealedKey,
			PartsDone:       2,
			StoredHashState: slices.Clone(stored[:200]),
		}}
		uploads.resumeOut = transfer.Upload{Vault: remote, Blob: []byte("blob-resumed"), Done: []int{1, 2}}

		res, err := r.sendParts(t.Context(), [32]byte{}, [16]byte{})
		if err != nil {
			t.Fatalf("sendParts resume err = %v", err)
		}
		if uploads.startCalls != 0 || uploads.resumeCalls != 1 || !bytes.Equal(uploads.lastResumeBlob, []byte("blob-resumed")) {
			t.Fatalf("start=%d resume=%d blob=%q, want 0, 1, blob-resumed", uploads.startCalls, uploads.resumeCalls, uploads.lastResumeBlob)
		}
		if !bytes.Equal(crypto.lastOpenCtx, r.getKeyContext()) {
			t.Errorf("openCtx = %x, want %x", crypto.lastOpenCtx, r.getKeyContext())
		}
		if digest.restoreCalls != 1 {
			t.Errorf("restoreCalls = %d, want 1", digest.restoreCalls)
		}
		if len(uploads.puts) != 1 || uploads.puts[0].number != 3 || !bytes.Equal(uploads.puts[0].body, stored[200:250]) {
			t.Fatalf("puts = %+v, want only part 3", uploads.puts)
		}
		if res.BlobHash != sha256.Sum256(stored) || res.Key != key || !bytes.Equal(res.BlobID, []byte("blob-resumed")) {
			t.Errorf("res = %+v", res)
		}
	})

	t.Run("resumes with PartsDone 0 skips hash restore", func(t *testing.T) {
		t.Parallel()
		r, uploads, _, entries, crypto, digest := newBigRun(t)
		var key [32]byte
		key[0] = 0x33
		var salt [16]byte
		sealedKey, err := crypto.SealData(t.Context(), r.getKeyContext(), key[:])
		if err != nil {
			t.Fatal(err)
		}
		entries.entries = []transfer.UploadEntry{{
			FileID:     fileID,
			PlainSize:  stat.Size,
			Version:    uploadVersion,
			PlainHash:  stat.Hash,
			MTime:      stat.ModTime.UnixNano(),
			BlobID:     []byte("blob-zero"),
			PartSize:   100,
			PartCount:  3,
			StoredSize: 250,
			Salt:       salt[:],
			SealedKey:  sealedKey,
			PartsDone:  0,
		}}
		uploads.resumeOut = transfer.Upload{Vault: remote, Blob: []byte("blob-zero"), Done: nil}

		if _, err := r.sendParts(t.Context(), [32]byte{}, [16]byte{}); err != nil {
			t.Fatalf("sendParts err = %v", err)
		}
		if digest.restoreCalls != 0 || len(uploads.puts) != 3 {
			t.Fatalf("restoreCalls=%d puts=%d, want 0 and 3", digest.restoreCalls, len(uploads.puts))
		}
	})

	t.Run("rebuilds hash when PartsDone exceeds contiguous server parts", func(t *testing.T) {
		t.Parallel()
		r, uploads, _, entries, crypto, digest := newBigRun(t)
		var key [32]byte
		key[0] = 0x55
		var salt [16]byte
		sealedKey, err := crypto.SealData(t.Context(), r.getKeyContext(), key[:])
		if err != nil {
			t.Fatal(err)
		}
		entries.entries = []transfer.UploadEntry{{
			FileID:          fileID,
			PlainSize:       stat.Size,
			Version:         uploadVersion,
			PlainHash:       stat.Hash,
			MTime:           stat.ModTime.UnixNano(),
			BlobID:          []byte("blob-gap"),
			PartSize:        100,
			PartCount:       3,
			StoredSize:      250,
			Salt:            salt[:],
			SealedKey:       sealedKey,
			PartsDone:       3,
			StoredHashState: []byte("stale-state"),
		}}
		// Server holds parts 1 and 3, so contiguous held prefix is 1.
		uploads.resumeOut = transfer.Upload{Vault: remote, Blob: []byte("blob-gap"), Done: []int{1, 3}}

		res, err := r.sendParts(t.Context(), [32]byte{}, [16]byte{})
		if err != nil {
			t.Fatalf("sendParts err = %v", err)
		}
		if digest.restoreCalls != 0 {
			t.Errorf("restoreCalls = %d, want 0 when rebuilding", digest.restoreCalls)
		}
		if len(uploads.puts) != 2 || uploads.puts[0].number != 2 || uploads.puts[1].number != 3 {
			t.Fatalf("puts = %+v, want parts 2 and 3", uploads.puts)
		}
		if res.BlobHash != sha256.Sum256(stored) {
			t.Errorf("hash mismatch after rebuild")
		}
	})

	t.Run("starts fresh when server reports ErrUploadGone", func(t *testing.T) {
		t.Parallel()
		r, uploads, _, entries, _, _ := newBigRun(t)
		entries.entries = []transfer.UploadEntry{
			{FileID: otherID, Path: "keep.bin"},
			{FileID: fileID, BlobID: []byte("gone-blob")},
		}
		uploads.resumeErr = transfer.ErrUploadGone

		res, err := r.sendParts(t.Context(), [32]byte{1}, [16]byte{2})
		if err != nil {
			t.Fatalf("sendParts err = %v", err)
		}
		if uploads.resumeCalls != 1 || uploads.startCalls != 1 || !bytes.Equal(res.BlobID, []byte("blob-1")) {
			t.Fatalf("resume=%d start=%d blob=%q", uploads.resumeCalls, uploads.startCalls, res.BlobID)
		}
		if len(entries.entries) != 2 || !bytes.Equal(entries.entries[0].FileID, otherID) {
			t.Fatalf("other entry not preserved: %+v", entries.entries)
		}
	})

	t.Run("aborts and restarts when file stat differs from saved entry", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name   string
			mutate func(e *transfer.UploadEntry)
		}{
			{"hash differs", func(e *transfer.UploadEntry) { e.PlainHash = "old-hash" }},
			{"size differs", func(e *transfer.UploadEntry) { e.PlainSize = stat.Size - 1 }},
			{"mtime differs", func(e *transfer.UploadEntry) { e.MTime = stat.ModTime.Add(-time.Second).UnixNano() }},
		}
		for _, tc := range cases {
			r, uploads, _, entries, _, _ := newBigRun(t)
			e := transfer.UploadEntry{
				FileID:    fileID,
				Version:   uploadVersion,
				PlainHash: stat.Hash,
				PlainSize: stat.Size,
				MTime:     stat.ModTime.UnixNano(),
				BlobID:    []byte("old-blob"),
				PartSize:  100,
				PartCount: 3,
			}
			tc.mutate(&e)
			entries.entries = []transfer.UploadEntry{e}
			uploads.resumeOut = transfer.Upload{Vault: remote, Blob: []byte("old-blob")}

			res, err := r.sendParts(t.Context(), [32]byte{1}, [16]byte{2})
			if err != nil {
				t.Fatalf("%s: sendParts err = %v", tc.name, err)
			}
			if uploads.abortCalls != 1 || !bytes.Equal(uploads.lastAbortedBlob, []byte("old-blob")) {
				t.Errorf("%s: abortCalls=%d blob=%q, want 1 old-blob", tc.name, uploads.abortCalls, uploads.lastAbortedBlob)
			}
			if uploads.startCalls != 1 || !bytes.Equal(res.BlobID, []byte("blob-1")) {
				t.Errorf("%s: startCalls=%d blob=%q, want 1 blob-1", tc.name, uploads.startCalls, res.BlobID)
			}
		}
	})

	t.Run("drops upload on ErrFileChanged during sendRest", func(t *testing.T) {
		t.Parallel()
		r, uploads, _, entries, _, _ := newBigRun(t)
		calls := 0
		r.plain.read = func(start, length int64) (host.ByteRange, error) {
			calls++
			if calls == 2 {
				changed := stat
				changed.Hash = "modified"
				return host.ByteRange{Content: stored[:1], Stat: changed}, nil
			}
			end := min(start+length, int64(len(stored)))
			return host.ByteRange{Content: stored[start:end], Stat: stat}, nil
		}
		_, err := r.sendParts(t.Context(), [32]byte{1}, [16]byte{2})
		if !errors.Is(err, ErrFileChanged) {
			t.Fatalf("err = %v, want ErrFileChanged", err)
		}
		if uploads.abortCalls != 1 || len(entries.entries) != 0 {
			t.Fatalf("abortCalls=%d entries=%d, want 1 and 0", uploads.abortCalls, len(entries.entries))
		}
	})

	t.Run("drops upload on ErrFileChanged during final check and joins drop errors", func(t *testing.T) {
		t.Parallel()
		r, uploads, _, entries, _, _ := newBigRun(t)
		abortErr := errors.New("abort failed")
		uploads.abortErr = abortErr
		calls := 0
		r.plain.read = func(start, length int64) (host.ByteRange, error) {
			calls++
			if start == 0 && length == 1 {
				changed := stat
				changed.Size = stat.Size + 5
				return host.ByteRange{Content: stored[:1], Stat: changed}, nil
			}
			end := min(start+length, int64(len(stored)))
			return host.ByteRange{Content: stored[start:end], Stat: stat}, nil
		}
		_, err := r.sendParts(t.Context(), [32]byte{1}, [16]byte{2})
		if !errors.Is(err, ErrFileChanged) || !errors.Is(err, abortErr) {
			t.Fatalf("err = %v, want joined ErrFileChanged and abortErr", err)
		}
		if uploads.abortCalls != 1 || len(entries.entries) != 0 {
			t.Fatalf("abortCalls=%d entries=%d, want 1 and 0", uploads.abortCalls, len(entries.entries))
		}
	})

	t.Run("keeps entry on non-change PutPart error", func(t *testing.T) {
		t.Parallel()
		r, uploads, _, entries, _, _ := newBigRun(t)
		sentinel := errors.New("network blip")
		uploads.putErr = sentinel
		uploads.putErrAt = 2

		_, err := r.sendParts(t.Context(), [32]byte{1}, [16]byte{2})
		if !errors.Is(err, sentinel) {
			t.Fatalf("err = %v, want %v", err, sentinel)
		}
		if uploads.abortCalls != 0 || len(entries.entries) != 1 || entries.entries[0].PartsDone != 1 {
			t.Fatalf("abortCalls=%d entries=%+v, want 0 aborts and PartsDone=1", uploads.abortCalls, entries.entries)
		}
	})

	t.Run("readPart accepts io.EOF and propagates non-EOF and hash errors", func(t *testing.T) {
		t.Parallel()
		_, _, _, _, _, digest := newBigRun(t)
		s := &session{
			up:     transfer.Upload{PartSize: 100, PartCount: 1},
			sealer: &fakeStoredBlob{storedSize: 10, readFn: func(p []byte, _ int64, _ io.ReaderAt) (int, error) { return copy(p, "0123456789"), io.EOF }},
			hasher: digest,
		}
		got, err := s.readPart(1, make([]byte, 10))
		if err != nil || string(got) != "0123456789" {
			t.Fatalf("readPart EOF got (%q, %v), want (0123456789, nil)", got, err)
		}

		sentinel := errors.New("sealer boom")
		s.sealer = &fakeStoredBlob{storedSize: 10, readFn: func(_ []byte, _ int64, _ io.ReaderAt) (int, error) { return 0, sentinel }}
		if _, err := s.readPart(1, make([]byte, 10)); !errors.Is(err, sentinel) {
			t.Fatalf("readPart sealer err = %v, want %v", err, sentinel)
		}

		hashErr := errors.New("hash boom")
		s.sealer = &fakeStoredBlob{storedSize: 10, readFn: func(p []byte, _ int64, _ io.ReaderAt) (int, error) { return len(p), nil }}
		digest.writeErr = hashErr
		if _, err := s.readPart(1, make([]byte, 10)); !errors.Is(err, hashErr) {
			t.Fatalf("readPart hash err = %v, want %v", err, hashErr)
		}
	})

	t.Run("error paths across open, start, resume, restoreHash, keep, finish", func(t *testing.T) {
		t.Parallel()
		sentinel := errors.New("injected error")

		t.Run("open ReadUploads error", func(t *testing.T) {
			t.Parallel()
			r, _, _, entries, _, _ := newBigRun(t)
			entries.readErr = sentinel
			if _, err := r.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
		})

		t.Run("resume non-gone error stops without starting", func(t *testing.T) {
			t.Parallel()
			r, uploads, _, entries, _, _ := newBigRun(t)
			entries.entries = []transfer.UploadEntry{{FileID: fileID, BlobID: []byte("b")}}
			uploads.resumeErr = sentinel
			if _, err := r.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
			if uploads.startCalls != 0 {
				t.Fatalf("startCalls = %d, want 0", uploads.startCalls)
			}
		})

		t.Run("resume OpenData error", func(t *testing.T) {
			t.Parallel()
			r, uploads, _, entries, crypto, _ := newBigRun(t)
			entries.entries = []transfer.UploadEntry{{
				FileID: fileID, Version: uploadVersion, PlainHash: stat.Hash, PlainSize: stat.Size,
				MTime: stat.ModTime.UnixNano(), BlobID: []byte("b"), Salt: make([]byte, 16),
			}}
			uploads.resumeOut = transfer.Upload{Blob: []byte("b")}
			crypto.openErr = sentinel
			if _, err := r.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
		})

		t.Run("resume NewSealer error", func(t *testing.T) {
			t.Parallel()
			r, uploads, cipher, entries, crypto, _ := newBigRun(t)
			sealedKey, err := crypto.SealData(t.Context(), r.getKeyContext(), make([]byte, 32))
			if err != nil {
				t.Fatal(err)
			}
			entries.entries = []transfer.UploadEntry{{
				FileID: fileID, Version: uploadVersion, PlainHash: stat.Hash, PlainSize: stat.Size, MTime: stat.ModTime.UnixNano(),
				BlobID: []byte("b"), Salt: make([]byte, 16), SealedKey: sealedKey,
			}}
			uploads.resumeOut = transfer.Upload{Blob: []byte("b")}
			cipher.sealerErr = sentinel
			if _, err := r.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
		})

		t.Run("resume restoreHash unmarshal error", func(t *testing.T) {
			t.Parallel()
			r, uploads, _, entries, crypto, digest := newBigRun(t)
			sealedKey, err := crypto.SealData(t.Context(), r.getKeyContext(), make([]byte, 32))
			if err != nil {
				t.Fatal(err)
			}
			entries.entries = []transfer.UploadEntry{{
				FileID: fileID, Version: uploadVersion, PlainHash: stat.Hash, PlainSize: stat.Size, MTime: stat.ModTime.UnixNano(),
				BlobID: []byte("b"), PartSize: 100, PartCount: 3, Salt: make([]byte, 16),
				SealedKey: sealedKey, PartsDone: 1, StoredHashState: []byte("bad"),
			}}
			uploads.resumeOut = transfer.Upload{Blob: []byte("b"), Done: []int{1}}
			digest.restoreErr = sentinel
			if _, err := r.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
		})

		t.Run("resume restoreHash rebuild readPart error", func(t *testing.T) {
			t.Parallel()
			r, uploads, _, entries, crypto, digest := newBigRun(t)
			sealedKey, err := crypto.SealData(t.Context(), r.getKeyContext(), make([]byte, 32))
			if err != nil {
				t.Fatal(err)
			}
			entries.entries = []transfer.UploadEntry{{
				FileID: fileID, Version: uploadVersion, PlainHash: stat.Hash, PlainSize: stat.Size, MTime: stat.ModTime.UnixNano(),
				BlobID: []byte("b"), PartSize: 100, PartCount: 3, Salt: make([]byte, 16),
				SealedKey: sealedKey, PartsDone: 2,
			}}
			uploads.resumeOut = transfer.Upload{Blob: []byte("b"), Done: []int{1}}
			digest.writeErr = sentinel
			if _, err := r.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
		})

		t.Run("start NewSealer, Uploads.Start, SealData, WriteUploads errors", func(t *testing.T) {
			t.Parallel()
			r1, _, cipher1, _, _, _ := newBigRun(t)
			cipher1.sealerErr = sentinel
			if _, err := r1.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
				t.Fatalf("NewSealer err = %v, want %v", err, sentinel)
			}

			r2, uploads2, _, _, _, _ := newBigRun(t)
			uploads2.startErr = sentinel
			if _, err := r2.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
				t.Fatalf("Start err = %v, want %v", err, sentinel)
			}

			r3, uploads3, _, _, crypto3, _ := newBigRun(t)
			crypto3.sealErr = sentinel
			if _, err := r3.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
				t.Fatalf("SealData err = %v, want %v", err, sentinel)
			}

			r4, uploads4, _, entries4, _, _ := newBigRun(t)
			entries4.writeErr = sentinel
			if _, err := r4.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
				t.Fatalf("WriteUploads err = %v, want %v", err, sentinel)
			}
			if uploads3.startCalls != 0 || uploads4.abortCalls != 1 {
				t.Errorf("reservations after sealing failed = %d, aborts after persistence failed = %d", uploads3.startCalls, uploads4.abortCalls)
			}
		})

		t.Run("keep Save, ReadUploads, WriteUploads, and Finish errors", func(t *testing.T) {
			t.Parallel()
			r1, _, _, _, _, digest1 := newBigRun(t)
			digest1.saveErr = sentinel
			if _, err := r1.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
				t.Fatalf("Save err = %v, want %v", err, sentinel)
			}

			r2, _, _, entries2, _, _ := newBigRun(t)
			entries2.readErr = sentinel
			entries2.readErrAt = 2
			if _, err := r2.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
				t.Fatalf("keep ReadUploads err = %v, want %v", err, sentinel)
			}

			r3, _, _, entries3, _, _ := newBigRun(t)
			entries3.writeErr = sentinel
			entries3.writeErrAt = 2
			if _, err := r3.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
				t.Fatalf("keep WriteUploads err = %v, want %v", err, sentinel)
			}

			r4, uploads4, _, _, _, _ := newBigRun(t)
			uploads4.finishErr = sentinel
			if _, err := r4.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
				t.Fatalf("Finish err = %v, want %v", err, sentinel)
			}
		})

		t.Run("removeEntry ReadUploads error", func(t *testing.T) {
			t.Parallel()
			r, _, _, entries, _, _ := newBigRun(t)
			entries.readErr = sentinel
			if err := r.removeEntry(t.Context(), transfer.UploadEntry{FileID: fileID}); !errors.Is(err, sentinel) {
				t.Fatalf("removeEntry err = %v, want %v", err, sentinel)
			}
		})
	})
}
