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
