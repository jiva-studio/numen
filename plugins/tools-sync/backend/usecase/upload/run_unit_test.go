package upload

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

type fakeTransfers struct {
	ports.Transfers
	readFn func(ctx context.Context, path string, start, length int64) (host.ByteRange, error)
}

func (f *fakeTransfers) ReadBytes(ctx context.Context, path string, start, length int64) (host.ByteRange, error) {
	return f.readFn(ctx, path, start, length)
}

type fakeHost struct {
	ports.Host
	transfers ports.Transfers
	lastVault domain.VaultID
}

func (f *fakeHost) GetTransfers(id domain.VaultID) ports.Transfers {
	f.lastVault = id
	return f.transfers
}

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

type seqRandom struct {
	next byte
	err  error
}

func (r *seqRandom) Read(p []byte) (int, error) {
	if r.err != nil {
		return 0, r.err
	}
	for i := range p {
		r.next++
		p[i] = r.next
	}
	return len(p), nil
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

func memoryTransfers(data []byte, stat domain.FileStat) *fakeTransfers {
	return &fakeTransfers{
		readFn: func(_ context.Context, _ string, start, length int64) (host.ByteRange, error) {
			if start >= int64(len(data)) {
				return host.ByteRange{Content: nil, Stat: stat}, nil
			}
			end := min(start+length, int64(len(data)))
			return host.ByteRange{Content: slices.Clone(data[start:end]), Stat: stat}, nil
		},
	}
}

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

func TestExecute_SendWholeSuccessAndErrors(t *testing.T) {
	t.Parallel()
	plain := []byte("hello world")
	stat := domain.FileStat{Hash: note.Hash(plain), Size: int64(len(plain)), ModTime: fixedTime()}
	fileID := unitFileID(10)
	remote := unitRemoteID()

	newFixture := func(path string) (*UploadFile, *fakeUploads, *fakeBlobEncoder, *fakeHost, transfer.UploadInput) {
		t.Helper()
		uploads := &fakeUploads{startOut: transfer.Upload{Vault: remote, Blob: []byte("blob-whole")}}
		cipher := &fakeBlobEncoder{sealer: &fakeStoredBlob{storedSize: note.BigFileLimit}}
		h := &fakeHost{transfers: memoryTransfers(plain, stat)}
		u := NewUploadFile(Deps{
			Uploads: uploads,
			Cipher:  cipher,
			Entries: &fakeUploadEntries{},
			Crypto:  &fakeCrypto{},
			Host:    h,
			Random:  &seqRandom{},
			Digests: &fakeDigests{},
		})
		in := transfer.UploadInput{Vault: unitVaultID, RemoteID: remote, Path: path, Stat: stat, FileID: fileID}
		return u, uploads, cipher, h, in
	}

	t.Run("uploads markdown file with compressible flag at BigFileLimit boundary", func(t *testing.T) {
		t.Parallel()
		u, uploads, cipher, h, in := newFixture("notes/hello.md")
		res, err := u.Execute(t.Context(), in)
		if err != nil {
			t.Fatalf("Execute err = %v", err)
		}
		wantBlob := slices.Concat([]byte("sealed:"), plain)
		if h.lastVault != unitVaultID {
			t.Errorf("vault = %q, want %q", h.lastVault, unitVaultID)
		}
		if cipher.sealCalls != 1 || !cipher.lastCompressible || cipher.lastSealFileID != [16]byte(fileID) {
			t.Errorf("sealCalls=%d isCompressible=%v fileID=%x", cipher.sealCalls, cipher.lastCompressible, cipher.lastSealFileID)
		}
		if !bytes.Equal(cipher.lastSealPlain, plain) {
			t.Errorf("plain = %q, want %q", cipher.lastSealPlain, plain)
		}
		if uploads.startCalls != 1 || uploads.lastStartSize != int64(len(wantBlob)) || !bytes.Equal(uploads.lastStartVault, remote) {
			t.Errorf("Start calls=%d size=%d vault=%x, want 1, %d, %x", uploads.startCalls, uploads.lastStartSize, uploads.lastStartVault, len(wantBlob), remote)
		}
		if len(uploads.puts) != 1 || uploads.puts[0].number != 1 || !bytes.Equal(uploads.puts[0].body, wantBlob) || !bytes.Equal(uploads.puts[0].blob, []byte("blob-whole")) {
			t.Errorf("puts = %+v, want single part 1 with sealed blob", uploads.puts)
		}
		if uploads.finishCalls != 1 {
			t.Errorf("finishCalls = %d, want 1", uploads.finishCalls)
		}
		if !bytes.Equal(res.BlobID, []byte("blob-whole")) || res.BlobHash != sha256.Sum256(wantBlob) || res.BlobSize != uint64(len(wantBlob)) || res.Key != cipher.lastSealKey {
			t.Errorf("result = %+v, mismatch", res)
		}
	})

	t.Run("rejects bytes inconsistent with the returned stat", func(t *testing.T) {
		u, uploads, _, h, in := newFixture("report.pdf")
		h.transfers = memoryTransfers(bytes.Repeat([]byte("x"), len(plain)), stat)
		_, err := u.Execute(t.Context(), in)
		if !errors.Is(err, ErrFileChanged) || uploads.startCalls != 0 {
			t.Fatalf("upload error = %v, reservations = %d", err, uploads.startCalls)
		}
	})
	t.Run("uploads binary file with compressible false", func(t *testing.T) {
		t.Parallel()
		u, _, cipher, _, in := newFixture("media/image.png")
		if _, err := u.Execute(t.Context(), in); err != nil {
			t.Fatalf("Execute err = %v", err)
		}
		if cipher.lastCompressible {
			t.Errorf("isCompressible = true, want false for .png")
		}
	})

	t.Run("propagates secret, sealer, read, check, seal, start, put, finish errors", func(t *testing.T) {
		t.Parallel()
		sentinel := errors.New("boom")

		t.Run("random read error", func(t *testing.T) {
			t.Parallel()
			u, _, _, _, in := newFixture("a.md")
			u.deps.Random = &seqRandom{err: sentinel}
			if _, err := u.Execute(t.Context(), in); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
		})

		t.Run("generate salt error", func(t *testing.T) {
			t.Parallel()
			u, _, cipher, _, in := newFixture("a.md")
			cipher.saltErr = sentinel
			if _, err := u.Execute(t.Context(), in); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
		})

		t.Run("new sealer error", func(t *testing.T) {
			t.Parallel()
			u, _, cipher, _, in := newFixture("a.md")
			cipher.sealerErr = sentinel
			if _, err := u.Execute(t.Context(), in); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
		})

		t.Run("readAll error", func(t *testing.T) {
			t.Parallel()
			u, _, _, h, in := newFixture("a.md")
			h.transfers = &fakeTransfers{readFn: func(_ context.Context, _ string, _, _ int64) (host.ByteRange, error) {
				return host.ByteRange{}, sentinel
			}}
			if _, err := u.Execute(t.Context(), in); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
		})

		t.Run("check detects file changed after read", func(t *testing.T) {
			t.Parallel()
			u, _, _, h, in := newFixture("a.md")
			calls := 0
			h.transfers = &fakeTransfers{readFn: func(_ context.Context, _ string, start, length int64) (host.ByteRange, error) {
				calls++
				if calls == 1 {
					return host.ByteRange{Content: plain[start:min(start+length, int64(len(plain)))], Stat: stat}, nil
				}
				changed := stat
				changed.Hash = "changed"
				return host.ByteRange{Content: plain[:1], Stat: changed}, nil
			}}
			if _, err := u.Execute(t.Context(), in); !errors.Is(err, ErrFileChanged) {
				t.Fatalf("err = %v, want ErrFileChanged", err)
			}
		})

		t.Run("seal error", func(t *testing.T) {
			t.Parallel()
			u, _, cipher, _, in := newFixture("a.md")
			cipher.sealErr = sentinel
			if _, err := u.Execute(t.Context(), in); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
		})

		t.Run("start error", func(t *testing.T) {
			t.Parallel()
			u, uploads, _, _, in := newFixture("a.md")
			uploads.startErr = sentinel
			if _, err := u.Execute(t.Context(), in); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
		})

		t.Run("put part error", func(t *testing.T) {
			t.Parallel()
			u, uploads, _, _, in := newFixture("a.md")
			uploads.putErr = sentinel
			if _, err := u.Execute(t.Context(), in); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
		})

		t.Run("finish error", func(t *testing.T) {
			t.Parallel()
			u, uploads, _, _, in := newFixture("a.md")
			uploads.finishErr = sentinel
			if _, err := u.Execute(t.Context(), in); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
		})
	})
}

func TestExecute_RoutesABigFileToTheParts(t *testing.T) {
	t.Parallel()
	stored := make([]byte, 250)
	for i := range stored {
		stored[i] = byte(i%251 + 1)
	}
	stat := domain.FileStat{Hash: note.Hash(stored), Size: int64(len(stored)), ModTime: fixedTime()}
	fileID := unitFileID(20)
	remote := unitRemoteID()
	uploads := &fakeUploads{
		startOut: transfer.Upload{Vault: remote, Blob: []byte("blob-big"), PartSize: 100, PartCount: 2},
	}
	cipher := &fakeBlobEncoder{
		sealer: &fakeStoredBlob{
			storedSize: note.BigFileLimit + 1,
			readFn: func(p []byte, _ int64, _ io.ReaderAt) (int, error) {
				for i := range p {
					p[i] = 0x5a
				}
				return len(p), nil
			},
		},
	}
	entries := &fakeUploadEntries{}
	h := &fakeHost{transfers: memoryTransfers(stored, stat)}
	u := NewUploadFile(Deps{
		Uploads: uploads,
		Cipher:  cipher,
		Entries: entries,
		Crypto:  &fakeCrypto{},
		Host:    h,
		Random:  &seqRandom{},
		Digests: &fakeDigests{},
	})
	in := transfer.UploadInput{Vault: unitVaultID, RemoteID: remote, Path: "big.bin", Stat: stat, FileID: fileID}
	res, err := u.Execute(t.Context(), in)
	if err != nil {
		t.Fatalf("Execute err = %v", err)
	}
	if !bytes.Equal(res.BlobID, []byte("blob-big")) || res.BlobSize != uint64(note.BigFileLimit+1) || len(uploads.puts) != 2 || uploads.finishCalls != 1 {
		t.Fatalf("res=%+v puts=%d finish=%d", res, len(uploads.puts), uploads.finishCalls)
	}
}
