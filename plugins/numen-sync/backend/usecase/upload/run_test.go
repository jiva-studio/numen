package upload

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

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

func makeBigFile() ([]byte, domain.FileStat) {
	stored := make([]byte, 250)
	for i := range stored {
		stored[i] = byte(i%251 + 1)
	}
	return stored, domain.FileStat{Hash: note.Hash(stored), Size: int64(len(stored)), ModTime: fixedTime()}
}

type bigRun struct {
	run     *run
	uploads *fakeUploads
	cipher  *fakeBlobEncoder
	entries *fakeUploadEntries
	crypto  *fakeCrypto
	digest  *fakeDigest
}

func newBigRun(t *testing.T) bigRun {
	t.Helper()
	ctx := t.Context()
	stored, stat := makeBigFile()
	uploads := &fakeUploads{
		startOut: transfer.Upload{Vault: unitRemoteID(), Blob: []byte("blob-1"), PartSize: 100, PartCount: 3},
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
	h := &fakeHost{transfers: memoryTransfers(stored, stat)}
	in := transfer.UploadInput{
		Vault: unitVaultID, RemoteID: unitRemoteID(), Path: "video.mp4", Stat: stat, FileID: unitFileID(20), ParentRev: []byte("rev-parent"),
	}
	pr := &plainReader{
		read: func(start, length int64) (host.ByteRange, error) {
			return h.transfers.ReadBytes(ctx, in.Path, start, length)
		},
		stat: stat,
		size: stat.Size,
	}
	r := &run{
		deps: Deps{
			Uploads: uploads,
			Cipher:  cipher,
			Entries: entries,
			Crypto:  crypto,
			Host:    h,
			Random:  &seqRandom{},
			Digests: &fakeDigests{next: digest},
		},
		in:    in,
		plain: pr,
	}
	return bigRun{run: r, uploads: uploads, cipher: cipher, entries: entries, crypto: crypto, digest: digest}
}

func TestExecute_SendsABigFileInParts(t *testing.T) {
	t.Parallel()
	stored, stat := makeBigFile()
	uploads := &fakeUploads{
		startOut: transfer.Upload{Vault: unitRemoteID(), Blob: []byte("blob-big"), PartSize: 100, PartCount: 2},
	}
	cipher := &fakeBlobEncoder{
		sealer: &fakeStoredBlob{
			storedSize: note.BigFileLimit + 1,
			readFn: func(p []byte, offset int64, plain io.ReaderAt) (int, error) {
				if offset == 0 {
					if _, err := plain.ReadAt(make([]byte, len(stored)), 0); err != nil {
						return 0, err
					}
				}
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
	in := transfer.UploadInput{Vault: unitVaultID, RemoteID: unitRemoteID(), Path: "big.bin", Stat: stat, FileID: unitFileID(20)}
	res, err := u.Execute(t.Context(), in)
	if err != nil {
		t.Fatalf("Execute err = %v", err)
	}
	if !bytes.Equal(res.BlobID, []byte("blob-big")) || res.BlobSize != uint64(note.BigFileLimit+1) || len(uploads.puts) != 2 || uploads.finishCalls != 1 {
		t.Fatalf("res=%+v puts=%d finish=%d", res, len(uploads.puts), uploads.finishCalls)
	}
}

func TestSendParts_AbortsWhenTheBytesDifferFromTheHashOfTheFile(t *testing.T) {
	stored, stat := makeBigFile()
	big := newBigRun(t)
	r, uploads, entries := big.run, big.uploads, big.entries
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
}

func TestSendParts_AbortsAResumedUploadWhenTheBytesChangedWithTheSameStat(t *testing.T) {
	stored, stat := makeBigFile()
	big := newBigRun(t)
	r, uploads, entries := big.run, big.uploads, big.entries
	uploads.putErr = errors.New("offline")
	uploads.putErrPart = 2
	if _, err := r.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); err == nil || len(entries.entries) != 1 {
		t.Fatalf("could not interrupt multipart upload: %v", err)
	}
	uploads.resumeOut = uploads.startOut
	uploads.resumeOut.Done = []int{1}
	uploads.putErr = nil
	r.plain.read = func(start, length int64) (host.ByteRange, error) {
		b := slices.Clone(stored[start:min(start+length, int64(len(stored)))])
		if at := int64(150); start <= at && at < start+int64(len(b)) {
			b[at-start]++
		}
		return host.ByteRange{Content: b, Stat: stat}, nil
	}
	_, err := r.sendParts(t.Context(), [32]byte{3}, [16]byte{4})
	if !errors.Is(err, ErrFileChanged) || uploads.abortCalls != 1 || uploads.finishCalls != 0 {
		t.Fatalf("resume error = %v, aborts = %d, completions = %d", err, uploads.abortCalls, uploads.finishCalls)
	}
}

func TestSendParts_StartsAgainWithANewKeyAfterAnUploadOfAnEarlierFormat(t *testing.T) {
	big := newBigRun(t)
	r, uploads, entries := big.run, big.uploads, big.entries
	uploads.putErr = errors.New("offline")
	uploads.putErrPart = 2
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
}

func TestSendParts_SendsEveryPartOfANewUploadAndHashesTheirBytes(t *testing.T) {
	t.Parallel()
	stored, _ := makeBigFile()
	big := newBigRun(t)
	r, uploads, entries, crypto, digest := big.run, big.uploads, big.entries, big.crypto, big.digest
	entries.entries = []transfer.UploadEntry{{FileID: unitFileID(99), Path: "other.bin"}}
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
	slices.SortFunc(uploads.puts, func(a, b recordedPut) int { return a.number - b.number })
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
	wantCtx := slices.Concat([]byte(keyContext), unitRemoteID(), unitFileID(20))
	if !bytes.Equal(crypto.lastSealCtx, wantCtx) {
		t.Errorf("sealCtx = %x, want %x", crypto.lastSealCtx, wantCtx)
	}
	if len(entries.entries) != 2 {
		t.Fatalf("entries len = %d, want 2 (other + current)", len(entries.entries))
	}
	saved := entries.entries[1]
	if saved.PartsDone != 3 || saved.PartSize != 100 || saved.PartCount != 3 || saved.StoredSize != 250 || !bytes.Equal(saved.ParentRev, []byte("rev-parent")) {
		t.Errorf("saved entry = %+v", saved)
	}
}

func TestSendParts_ResumesFromTheSavedStateOfTheHash(t *testing.T) {
	t.Parallel()
	stored, stat := makeBigFile()
	big := newBigRun(t)
	r, uploads, entries, crypto, digest := big.run, big.uploads, big.entries, big.crypto, big.digest
	var key [32]byte
	key[0] = 0x77
	var salt [16]byte
	salt[0] = 0x22
	sealedKey, err := crypto.SealData(t.Context(), getKeyContext(r.in), key[:])
	if err != nil {
		t.Fatal(err)
	}
	entries.entries = []transfer.UploadEntry{{
		FileID:          unitFileID(20),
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
		Plain:           transfer.PlainProgress{HashState: slices.Clone(stored[:200]), Hashed: 200, TailHash: nil},
	}}
	uploads.resumeOut = transfer.Upload{Vault: unitRemoteID(), Blob: []byte("blob-resumed"), Done: []int{1, 2}}

	res, err := r.sendParts(t.Context(), [32]byte{}, [16]byte{})
	if err != nil {
		t.Fatalf("sendParts resume err = %v", err)
	}
	if uploads.startCalls != 0 || uploads.resumeCalls != 1 || !bytes.Equal(uploads.lastResumeBlob, []byte("blob-resumed")) {
		t.Fatalf("start=%d resume=%d blob=%q, want 0, 1, blob-resumed", uploads.startCalls, uploads.resumeCalls, uploads.lastResumeBlob)
	}
	if !bytes.Equal(crypto.lastOpenCtx, getKeyContext(r.in)) {
		t.Errorf("openCtx = %x, want %x", crypto.lastOpenCtx, getKeyContext(r.in))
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
}

func TestSendParts_RestoresNoHashWhenNoPartWasSent(t *testing.T) {
	t.Parallel()
	_, stat := makeBigFile()
	big := newBigRun(t)
	r, uploads, entries, crypto, digest := big.run, big.uploads, big.entries, big.crypto, big.digest
	var key [32]byte
	key[0] = 0x33
	var salt [16]byte
	sealedKey, err := crypto.SealData(t.Context(), getKeyContext(r.in), key[:])
	if err != nil {
		t.Fatal(err)
	}
	entries.entries = []transfer.UploadEntry{{
		FileID:     unitFileID(20),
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
	uploads.resumeOut = transfer.Upload{Vault: unitRemoteID(), Blob: []byte("blob-zero"), Done: nil}

	if _, err := r.sendParts(t.Context(), [32]byte{}, [16]byte{}); err != nil {
		t.Fatalf("sendParts err = %v", err)
	}
	if digest.restoreCalls != 0 || len(uploads.puts) != 3 {
		t.Fatalf("restoreCalls=%d puts=%d, want 0 and 3", digest.restoreCalls, len(uploads.puts))
	}
}

func TestSendParts_ReadsThePartsOfTheServerAgainForTheHashWhenOneIsMissing(t *testing.T) {
	t.Parallel()
	stored, stat := makeBigFile()
	big := newBigRun(t)
	r, uploads, entries, crypto, digest := big.run, big.uploads, big.entries, big.crypto, big.digest
	var key [32]byte
	key[0] = 0x55
	var salt [16]byte
	sealedKey, err := crypto.SealData(t.Context(), getKeyContext(r.in), key[:])
	if err != nil {
		t.Fatal(err)
	}
	entries.entries = []transfer.UploadEntry{{
		FileID:          unitFileID(20),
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
	// Server holds parts 1 and 3, so contiguous held prefix is 1; part 3 is read for the hash and not sent again.
	uploads.resumeOut = transfer.Upload{Vault: unitRemoteID(), Blob: []byte("blob-gap"), Done: []int{1, 3}}

	res, err := r.sendParts(t.Context(), [32]byte{}, [16]byte{})
	if err != nil {
		t.Fatalf("sendParts err = %v", err)
	}
	if digest.restoreCalls != 0 {
		t.Errorf("restoreCalls = %d, want 0 when rebuilding", digest.restoreCalls)
	}
	if len(uploads.puts) != 1 || uploads.puts[0].number != 2 {
		t.Fatalf("puts = %+v, want part 2 alone", uploads.puts)
	}
	if res.BlobHash != sha256.Sum256(stored) {
		t.Errorf("hash mismatch after rebuild")
	}
}

func TestSendParts_StartsAgainWhenTheServerHasNoUpload(t *testing.T) {
	t.Parallel()
	big := newBigRun(t)
	r, uploads, entries := big.run, big.uploads, big.entries
	entries.entries = []transfer.UploadEntry{
		{FileID: unitFileID(99), Path: "keep.bin"},
		{FileID: unitFileID(20), BlobID: []byte("gone-blob")},
	}
	uploads.resumeErr = transfer.ErrUploadGone

	res, err := r.sendParts(t.Context(), [32]byte{1}, [16]byte{2})
	if err != nil {
		t.Fatalf("sendParts err = %v", err)
	}
	if uploads.resumeCalls != 1 || uploads.startCalls != 1 || !bytes.Equal(res.BlobID, []byte("blob-1")) {
		t.Fatalf("resume=%d start=%d blob=%q", uploads.resumeCalls, uploads.startCalls, res.BlobID)
	}
	if len(entries.entries) != 2 || !bytes.Equal(entries.entries[0].FileID, unitFileID(99)) {
		t.Fatalf("other entry not preserved: %+v", entries.entries)
	}
}

func TestSendParts_AbortsTheSavedUploadAndStartsAgainWhenTheFileDiffers(t *testing.T) {
	t.Parallel()
	_, stat := makeBigFile()
	cases := []struct {
		name   string
		mutate func(e *transfer.UploadEntry)
	}{
		{"hash differs", func(e *transfer.UploadEntry) { e.PlainHash = "old-hash" }},
		{"size differs", func(e *transfer.UploadEntry) { e.PlainSize = stat.Size - 1 }},
		{"mtime differs", func(e *transfer.UploadEntry) { e.MTime = stat.ModTime.Add(-time.Second).UnixNano() }},
	}
	for _, tc := range cases {
		big := newBigRun(t)
		r, uploads, entries := big.run, big.uploads, big.entries
		e := transfer.UploadEntry{
			FileID:    unitFileID(20),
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
		uploads.resumeOut = transfer.Upload{Vault: unitRemoteID(), Blob: []byte("old-blob")}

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
}

func TestSendParts_DropsTheUploadWhenTheFileChangesBetweenParts(t *testing.T) {
	t.Parallel()
	stored, stat := makeBigFile()
	big := newBigRun(t)
	r, uploads, entries := big.run, big.uploads, big.entries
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
}

func TestSendParts_DropsTheUploadWhenTheFileChangedAtTheLastCheckAndJoinsTheErrorOfTheAbort(t *testing.T) {
	t.Parallel()
	stored, stat := makeBigFile()
	big := newBigRun(t)
	r, uploads, entries := big.run, big.uploads, big.entries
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
}

func TestSendParts_KeepsTheUploadWhenAPartFails(t *testing.T) {
	t.Parallel()
	big := newBigRun(t)
	r, uploads, entries := big.run, big.uploads, big.entries
	sentinel := errors.New("network blip")
	uploads.putErr = sentinel
	uploads.putErrPart = 2

	_, err := r.sendParts(t.Context(), [32]byte{1}, [16]byte{2})
	if !errors.Is(err, sentinel) {
		t.Fatalf("err = %v, want %v", err, sentinel)
	}
	if uploads.abortCalls != 0 || len(entries.entries) != 1 || entries.entries[0].PartsDone != 1 {
		t.Fatalf("abortCalls=%d entries=%+v, want 0 aborts and PartsDone=1", uploads.abortCalls, entries.entries)
	}
}

func TestReadPart_AcceptsTheEndOfTheFileAndReturnsTheOtherErrors(t *testing.T) {
	t.Parallel()
	digest := newBigRun(t).digest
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
}

func TestSendParts_ReturnsTheErrorOfTheSavedUploads(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("injected error")
	big := newBigRun(t)
	r, entries := big.run, big.entries
	entries.readErr = sentinel
	if _, err := r.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
		t.Fatalf("err = %v, want %v", err, sentinel)
	}
}

func TestSendParts_StartsNoUploadWhenTheResumeFails(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("injected error")
	big := newBigRun(t)
	r, uploads, entries := big.run, big.uploads, big.entries
	entries.entries = []transfer.UploadEntry{{FileID: unitFileID(20), BlobID: []byte("b")}}
	uploads.resumeErr = sentinel
	if _, err := r.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
		t.Fatalf("err = %v, want %v", err, sentinel)
	}
	if uploads.startCalls != 0 {
		t.Fatalf("startCalls = %d, want 0", uploads.startCalls)
	}
}

func TestSendParts_ReturnsTheErrorOfTheSealedKeyOfAResume(t *testing.T) {
	t.Parallel()
	_, stat := makeBigFile()
	sentinel := errors.New("injected error")
	big := newBigRun(t)
	r, uploads, entries, crypto := big.run, big.uploads, big.entries, big.crypto
	entries.entries = []transfer.UploadEntry{{
		FileID: unitFileID(20), Version: uploadVersion, PlainHash: stat.Hash, PlainSize: stat.Size,
		MTime: stat.ModTime.UnixNano(), BlobID: []byte("b"), Salt: make([]byte, 16),
	}}
	uploads.resumeOut = transfer.Upload{Blob: []byte("b")}
	crypto.openErr = sentinel
	if _, err := r.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
		t.Fatalf("err = %v, want %v", err, sentinel)
	}
}

func TestSendParts_ReturnsTheErrorOfTheSealerOfAResume(t *testing.T) {
	t.Parallel()
	_, stat := makeBigFile()
	sentinel := errors.New("injected error")
	big := newBigRun(t)
	r, uploads, cipher, entries, crypto := big.run, big.uploads, big.cipher, big.entries, big.crypto
	sealedKey, err := crypto.SealData(t.Context(), getKeyContext(r.in), make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	entries.entries = []transfer.UploadEntry{{
		FileID: unitFileID(20), Version: uploadVersion, PlainHash: stat.Hash, PlainSize: stat.Size, MTime: stat.ModTime.UnixNano(),
		BlobID: []byte("b"), Salt: make([]byte, 16), SealedKey: sealedKey,
	}}
	uploads.resumeOut = transfer.Upload{Blob: []byte("b")}
	cipher.sealerErr = sentinel
	if _, err := r.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
		t.Fatalf("err = %v, want %v", err, sentinel)
	}
}

func TestSendParts_ReturnsTheErrorOfTheSavedHash(t *testing.T) {
	t.Parallel()
	_, stat := makeBigFile()
	sentinel := errors.New("injected error")
	big := newBigRun(t)
	r, uploads, entries, crypto, digest := big.run, big.uploads, big.entries, big.crypto, big.digest
	sealedKey, err := crypto.SealData(t.Context(), getKeyContext(r.in), make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	entries.entries = []transfer.UploadEntry{{
		FileID: unitFileID(20), Version: uploadVersion, PlainHash: stat.Hash, PlainSize: stat.Size, MTime: stat.ModTime.UnixNano(),
		BlobID: []byte("b"), PartSize: 100, PartCount: 3, Salt: make([]byte, 16),
		SealedKey: sealedKey, PartsDone: 1, StoredHashState: []byte("bad"),
	}}
	uploads.resumeOut = transfer.Upload{Blob: []byte("b"), Done: []int{1}}
	digest.restoreErr = sentinel
	if _, err := r.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
		t.Fatalf("err = %v, want %v", err, sentinel)
	}
}

func TestSendParts_ReturnsTheErrorOfAPartReadAgainForTheHash(t *testing.T) {
	t.Parallel()
	_, stat := makeBigFile()
	sentinel := errors.New("injected error")
	big := newBigRun(t)
	r, uploads, entries, crypto, digest := big.run, big.uploads, big.entries, big.crypto, big.digest
	sealedKey, err := crypto.SealData(t.Context(), getKeyContext(r.in), make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	entries.entries = []transfer.UploadEntry{{
		FileID: unitFileID(20), Version: uploadVersion, PlainHash: stat.Hash, PlainSize: stat.Size, MTime: stat.ModTime.UnixNano(),
		BlobID: []byte("b"), PartSize: 100, PartCount: 3, Salt: make([]byte, 16),
		SealedKey: sealedKey, PartsDone: 2,
	}}
	uploads.resumeOut = transfer.Upload{Blob: []byte("b"), Done: []int{1}}
	digest.writeErr = sentinel
	if _, err := r.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
		t.Fatalf("err = %v, want %v", err, sentinel)
	}
}

func TestSendParts_ReturnsTheErrorsOfAStart(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("injected error")
	big1 := newBigRun(t)
	r1, cipher1 := big1.run, big1.cipher
	cipher1.sealerErr = sentinel
	if _, err := r1.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
		t.Fatalf("NewSealer err = %v, want %v", err, sentinel)
	}

	big2 := newBigRun(t)
	r2, uploads2 := big2.run, big2.uploads
	uploads2.startErr = sentinel
	if _, err := r2.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
		t.Fatalf("Start err = %v, want %v", err, sentinel)
	}

	big3 := newBigRun(t)
	r3, uploads3, crypto3 := big3.run, big3.uploads, big3.crypto
	crypto3.sealErr = sentinel
	if _, err := r3.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
		t.Fatalf("SealData err = %v, want %v", err, sentinel)
	}

	big4 := newBigRun(t)
	r4, uploads4, entries4 := big4.run, big4.uploads, big4.entries
	entries4.writeErr = sentinel
	if _, err := r4.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
		t.Fatalf("WriteUploads err = %v, want %v", err, sentinel)
	}
	if uploads3.startCalls != 0 || uploads4.abortCalls != 1 {
		t.Errorf("reservations after sealing failed = %d, aborts after persistence failed = %d", uploads3.startCalls, uploads4.abortCalls)
	}
}

func TestSendParts_ReturnsTheErrorsOfSavingAPartAndOfTheEnd(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("injected error")
	big1 := newBigRun(t)
	r1, digest1 := big1.run, big1.digest
	digest1.saveErr = sentinel
	if _, err := r1.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
		t.Fatalf("Save err = %v, want %v", err, sentinel)
	}

	big2 := newBigRun(t)
	r2, entries2 := big2.run, big2.entries
	entries2.readErr = sentinel
	entries2.readErrAt = 2
	if _, err := r2.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
		t.Fatalf("keep ReadUploads err = %v, want %v", err, sentinel)
	}

	big3 := newBigRun(t)
	r3, entries3 := big3.run, big3.entries
	entries3.writeErr = sentinel
	entries3.writeErrAt = 2
	if _, err := r3.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
		t.Fatalf("keep WriteUploads err = %v, want %v", err, sentinel)
	}

	big4 := newBigRun(t)
	r4, uploads4 := big4.run, big4.uploads
	uploads4.finishErr = sentinel
	if _, err := r4.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, sentinel) {
		t.Fatalf("Finish err = %v, want %v", err, sentinel)
	}
}

func TestRemoveEntry_ReturnsTheErrorOfTheSavedUploads(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("injected error")
	big := newBigRun(t)
	r, entries := big.run, big.entries
	entries.readErr = sentinel
	if err := r.removeEntry(t.Context(), transfer.UploadEntry{FileID: unitFileID(20)}); !errors.Is(err, sentinel) {
		t.Fatalf("removeEntry err = %v, want %v", err, sentinel)
	}
}

// partsRun is an upload of a file of 250 bytes in parts of 100, 100 and 50 through a sealer that stores the plain
// bytes as they are.
type partsRun struct {
	run     *run
	stored  []byte
	stat    domain.FileStat
	uploads *fakeUploads
	entries *fakeUploadEntries
	crypto  *fakeCrypto
	sent    *flightLog
}

func newPartsRun(t *testing.T) *partsRun {
	t.Helper()
	stored := make([]byte, 250)
	for i := range stored {
		stored[i] = byte(i%251 + 1)
	}
	stat := domain.FileStat{Path: "Videos/Trip.mp4", Hash: note.Hash(stored), Size: int64(len(stored)), ModTime: fixedTime()}
	p := &partsRun{
		stored: stored, stat: stat, entries: &fakeUploadEntries{}, crypto: &fakeCrypto{}, sent: &flightLog{},
		uploads: &fakeUploads{startOut: transfer.Upload{Vault: unitRemoteID(), Blob: []byte("blob-1"), PartSize: 100, PartCount: 3}},
	}
	in := transfer.UploadInput{Vault: unitVaultID, RemoteID: unitRemoteID(), Path: stat.Path, Stat: stat, FileID: unitFileID(50)}
	transfers := memoryTransfers(stored, stat)
	sealer := &fakeStoredBlob{storedSize: int64(len(stored)), readFn: func(b []byte, offset int64, plain io.ReaderAt) (int, error) {
		return plain.ReadAt(b, offset)
	}}
	p.run = &run{
		deps: Deps{
			Uploads: p.uploads, Cipher: &fakeBlobEncoder{sealer: sealer}, Entries: p.entries, Crypto: p.crypto,
			Host: &fakeHost{transfers: transfers}, Random: &seqRandom{}, Digests: &fakeDigests{}, Sent: p.sent,
		},
		in: in,
		plain: &plainReader{
			read: func(start, length int64) (host.ByteRange, error) {
				return transfers.ReadBytes(t.Context(), in.Path, start, length)
			},
			stat: stat, size: stat.Size,
		},
	}
	return p
}

func (p *partsRun) keep(t *testing.T, partsDone int) transfer.UploadEntry {
	t.Helper()
	sealedKey, err := p.crypto.SealData(t.Context(), getKeyContext(p.run.in), bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	done := min(int64(partsDone)*100, int64(len(p.stored)))
	tail := sha256.Sum256(p.stored[done-50 : done])
	return transfer.UploadEntry{
		Version: 2, FileID: p.run.in.FileID, Path: p.stat.Path, PlainSize: p.stat.Size, PlainHash: p.stat.Hash, MTime: p.stat.ModTime.UnixNano(),
		BlobID: []byte("blob-stored"), PartSize: 100, PartCount: 3, StoredSize: 250, Salt: make([]byte, 16), SealedKey: sealedKey,
		PartsDone: partsDone, StoredHashState: slices.Clone(p.stored[:done]),
		Plain: transfer.PlainProgress{HashState: slices.Clone(p.stored[:done]), Hashed: done, TailHash: tail[:]},
	}
}

func (p *partsRun) countEntriesOfTheFile() int {
	count := 0
	for _, e := range p.entries.entries {
		if bytes.Equal(e.FileID, p.run.in.FileID) {
			count++
		}
	}
	return count
}

func (p *partsRun) getPutNumbers() []int {
	numbers := make([]int, 0, len(p.uploads.puts))
	for _, put := range p.uploads.puts {
		numbers = append(numbers, put.number)
	}
	slices.Sort(numbers)
	return numbers
}

func TestSendParts_KeepsAnUploadOfFormatVersionTwo(t *testing.T) {
	t.Parallel()
	p := newPartsRun(t)

	if _, err := p.run.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); err != nil {
		t.Fatal(err)
	}

	if len(p.entries.entries) != 1 || p.entries.entries[0].Version != 2 {
		t.Errorf("stored entries = %+v, want one of format version 2", p.entries.entries)
	}
}

func TestSendParts_GoesOnFromAnUploadOfFormatVersionTwo(t *testing.T) {
	t.Parallel()
	p := newPartsRun(t)
	p.entries.entries = []transfer.UploadEntry{p.keep(t, 2)}
	p.uploads.resumeOut = transfer.Upload{Vault: unitRemoteID(), Blob: []byte("blob-stored"), Done: []int{1, 2}}

	result, err := p.run.sendParts(t.Context(), [32]byte{1}, [16]byte{2})

	if err != nil || !bytes.Equal(result.BlobID, []byte("blob-stored")) {
		t.Fatalf("sendParts = %+v, %v, want the stored blob", result, err)
	}
	if p.uploads.startCalls != 0 || !slices.Equal(p.getPutNumbers(), []int{3}) {
		t.Errorf("reservations = %d and parts sent %v, want none and part 3", p.uploads.startCalls, p.getPutNumbers())
	}
	if p.sent.sent != 250 {
		t.Errorf("bytes counted as sent = %d, want the 200 stored and the 50 of part 3", p.sent.sent)
	}
}

func TestSendParts_SendsTheFirstPartAgainWhenTheServerHasOnlyALaterOne(t *testing.T) {
	t.Parallel()
	p := newPartsRun(t)
	p.entries.entries = []transfer.UploadEntry{p.keep(t, 2)}
	p.uploads.resumeOut = transfer.Upload{Vault: unitRemoteID(), Blob: []byte("blob-stored"), Done: []int{2}}

	if _, err := p.run.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(p.getPutNumbers(), []int{1, 3}) {
		t.Errorf("parts sent = %v, want 1 and 3: the server holds only part 2", p.getPutNumbers())
	}
}

func TestSendParts_ReturnsTheFailureToReadAPartTheServerLost(t *testing.T) {
	t.Parallel()
	p := newPartsRun(t)
	p.entries.entries = []transfer.UploadEntry{p.keep(t, 2)}
	p.uploads.resumeOut = transfer.Upload{Vault: unitRemoteID(), Blob: []byte("blob-stored"), Done: []int{1}}
	rejected := errors.New("the file cannot be read")
	read := p.run.plain.read
	p.run.plain.read = func(start, length int64) (host.ByteRange, error) {
		if start < 100 {
			return host.ByteRange{}, rejected
		}
		return read(start, length)
	}

	_, err := p.run.sendParts(t.Context(), [32]byte{1}, [16]byte{2})

	if !errors.Is(err, rejected) {
		t.Errorf("sendParts = %v, want the failure to read part 1 again", err)
	}
}

func TestSendParts_ReturnsTheFailureToAbortTheUploadOfAChangedFile(t *testing.T) {
	t.Parallel()
	p := newPartsRun(t)
	stored := p.keep(t, 2)
	stored.PlainHash = note.Hash([]byte("the file before"))
	p.entries.entries = []transfer.UploadEntry{stored}
	p.uploads.abortErr = errors.New("the server rejected the abort")

	_, err := p.run.sendParts(t.Context(), [32]byte{1}, [16]byte{2})

	if !errors.Is(err, p.uploads.abortErr) || p.uploads.startCalls != 0 {
		t.Errorf("sendParts = %v after %d reservations, want the rejected abort and no reservation", err, p.uploads.startCalls)
	}
}

func TestSendParts_KeepsOneEntryOfAFileAfterItsStoredUploadIsDropped(t *testing.T) {
	t.Parallel()
	p := newPartsRun(t)
	stored := p.keep(t, 2)
	stored.PlainHash = note.Hash([]byte("the file before"))
	p.entries.entries = []transfer.UploadEntry{stored}
	p.uploads.putErr = errors.New("the bucket rejected the part")

	if _, err := p.run.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, p.uploads.putErr) {
		t.Fatalf("sendParts = %v, want the rejected part", err)
	}

	if got := p.countEntriesOfTheFile(); got != 1 {
		t.Errorf("entries of the file = %d, want the one of the new upload", got)
	}
}

func TestSendParts_ReturnsTheFailureToReadTheEntriesWhenAPartIsSent(t *testing.T) {
	t.Parallel()
	p := newPartsRun(t)
	p.entries.readErr, p.entries.readErrAt = errors.New("the entries cannot be read"), 3

	_, err := p.run.sendParts(t.Context(), [32]byte{1}, [16]byte{2})

	if !errors.Is(err, p.entries.readErr) {
		t.Errorf("sendParts = %v, want the failure to read the entries", err)
	}
}

func TestSendParts_FinishesAnUploadWhoseCompletionAnswerWasLost(t *testing.T) {
	t.Parallel()
	p := newPartsRun(t)
	p.entries.entries = []transfer.UploadEntry{p.keep(t, 3)}
	p.uploads.resumeErr = transfer.ErrUploadGone

	result, err := p.run.sendParts(t.Context(), [32]byte{1}, [16]byte{2})

	if err != nil || !bytes.Equal(result.BlobID, []byte("blob-stored")) {
		t.Fatalf("sendParts = %+v, %v, want the stored blob", result, err)
	}
	if p.uploads.startCalls != 0 || len(p.uploads.puts) != 0 {
		t.Errorf("reservations = %d and parts sent = %d, want none", p.uploads.startCalls, len(p.uploads.puts))
	}
}

func TestExecute_NamesTheFailureToMakeTheKeyOfAFile(t *testing.T) {
	t.Parallel()
	p := newPartsRun(t)
	p.run.deps.Random = &seqRandom{err: errors.New("no random bytes")}

	_, err := (&UploadFile{deps: p.run.deps}).Execute(t.Context(), p.run.in)

	if err == nil || !strings.Contains(err.Error(), "make the key of a file") {
		t.Errorf("Execute = %v, want the failure to make the key named", err)
	}
}

func TestExecute_CountsTheBytesOfAFileSentWhole(t *testing.T) {
	t.Parallel()
	p := newPartsRun(t)
	p.run.deps.Cipher = &fakeBlobEncoder{}

	if _, err := (&UploadFile{deps: p.run.deps}).Execute(t.Context(), p.run.in); err != nil {
		t.Fatal(err)
	}

	if want := int64(len("sealed:") + 250); p.sent.sent != want {
		t.Errorf("bytes counted as sent = %d, want the %d of the sealed body", p.sent.sent, want)
	}
}

func TestFinishSent_FinishesTheSentUploadOfTheFileAfterAnotherFile(t *testing.T) {
	t.Parallel()
	p := newPartsRun(t)
	other := p.keep(t, 1)
	other.FileID = unitFileID(90)
	p.entries.entries = []transfer.UploadEntry{other, p.keep(t, 3)}
	p.uploads.resumeErr = transfer.ErrUploadGone

	result, isFinished := finishSent(t.Context(), p.run.deps, p.run.in)

	if !isFinished || !bytes.Equal(result.BlobID, []byte("blob-stored")) || result.BlobSize != 250 {
		t.Errorf("finishSent = %+v, %v, want the stored blob of 250 bytes finished", result, isFinished)
	}
}

func TestFinishSent_SkipsAnUploadThatIsNotWhollySent(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		change func(e *transfer.UploadEntry)
	}{
		{name: "an upload in one body", change: func(e *transfer.UploadEntry) { e.PartCount, e.PartsDone = 0, 0 }},
		{name: "an upload with a part not sent", change: func(e *transfer.UploadEntry) { e.PartsDone = 2 }},
		{name: "an upload of a file that changed", change: func(e *transfer.UploadEntry) { e.PlainHash = note.Hash([]byte("the file before")) }},
		{name: "an upload of format version 1", change: func(e *transfer.UploadEntry) { e.Version = 1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := newPartsRun(t)
			stored := p.keep(t, 3)
			tc.change(&stored)
			p.entries.entries = []transfer.UploadEntry{stored}
			p.uploads.resumeErr = transfer.ErrUploadGone

			_, isFinished := finishSent(t.Context(), p.run.deps, p.run.in)

			if isFinished || p.uploads.finishCalls != 0 {
				t.Errorf("finishSent = %v after %d completions, want the upload to go on", isFinished, p.uploads.finishCalls)
			}
		})
	}
}
