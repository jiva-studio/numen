package commit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

type sealCall struct {
	key            [32]byte
	fileID         [16]byte
	plain          []byte
	isCompressible bool
}

type fakeBlobSealer struct {
	calls  []sealCall
	sealFn func(callIndex int, key [32]byte, fileID [16]byte, plain []byte, isCompressible bool) ([]byte, error)
}

func (f *fakeBlobSealer) Seal(_ io.Reader, key [32]byte, fileID [16]byte, plain []byte, isCompressible bool) ([]byte, error) {
	idx := len(f.calls)
	f.calls = append(f.calls, sealCall{
		key:            key,
		fileID:         fileID,
		plain:          bytes.Clone(plain),
		isCompressible: isCompressible,
	})
	if f.sealFn != nil {
		return f.sealFn(idx, key, fileID, plain, isCompressible)
	}
	return append([]byte("sealed:"), plain...), nil
}

type putCall struct {
	url  string
	body []byte
}

type fakeBlobUploader struct {
	mu             sync.Mutex
	reserveVaultID []byte
	reserveSizes   []uint64
	reserveCalls   int
	reserveFn      func(vaultID []byte, sizes []uint64) ([]transfer.BlobReservation, error)
	puts           []putCall
	putFn          func(callIndex int, url string, body []byte) error
}

func (f *fakeBlobUploader) ReserveBlobs(_ context.Context, vaultID []byte, sizes []uint64) ([]transfer.BlobReservation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reserveCalls++
	f.reserveVaultID = bytes.Clone(vaultID)
	f.reserveSizes = append([]uint64(nil), sizes...)
	if f.reserveFn != nil {
		return f.reserveFn(vaultID, sizes)
	}
	res := make([]transfer.BlobReservation, len(sizes))
	for i, sz := range sizes {
		res[i] = transfer.BlobReservation{
			ID:   []byte{byte(i + 1), 0xbb},
			URL:  "https://blobs.example/" + string(rune('a'+i)),
			Size: sz,
		}
	}
	return res, nil
}

func (f *fakeBlobUploader) PutBlob(_ context.Context, reservation transfer.BlobReservation, body []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	idx := len(f.puts)
	f.puts = append(f.puts, putCall{url: reservation.URL, body: bytes.Clone(body)})
	if f.putFn != nil {
		return f.putFn(idx, reservation.URL, body)
	}
	return nil
}

type commitCall struct {
	vaultID   []byte
	revisions []*note.Revision
}

type fakeRevisionWriter struct {
	calls    []commitCall
	commitFn func(callIndex int, vaultID []byte, revisions []*note.Revision) (note.CommitResult, error)
}

func (f *fakeRevisionWriter) Commit(_ context.Context, vaultID []byte, revisions []*note.Revision) (note.CommitResult, error) {
	idx := len(f.calls)
	cloned := make([]*note.Revision, len(revisions))
	for i, rev := range revisions {
		cp := *rev
		cloned[i] = &cp
	}
	f.calls = append(f.calls, commitCall{vaultID: bytes.Clone(vaultID), revisions: cloned})
	if f.commitFn != nil {
		return f.commitFn(idx, vaultID, revisions)
	}
	stored := make([]*note.StoredRevision, len(revisions))
	for i, rev := range revisions {
		stored[i] = &note.StoredRevision{ID: []byte{0x90, byte(i + 1)}, Revision: rev, Seq: uint64(i + 1)}
	}
	return note.CommitResult{IsCommitted: true, Seq: uint64(len(revisions)), Revisions: stored}, nil
}

type fakeRevisionFormat struct {
	messages []*note.Revision
}

func (f *fakeRevisionFormat) CheckRevision(*note.Revision) error { return nil }

func (f *fakeRevisionFormat) GetRevisionID(*note.Revision) [32]byte { return [32]byte{} }

func (f *fakeRevisionFormat) GetRevisionMessage(rev *note.Revision) []byte {
	cp := *rev
	f.messages = append(f.messages, &cp)
	return bytes.Join([][]byte{[]byte("msg:"), rev.FileID, rev.BlobID}, []byte(":"))
}

func (f *fakeRevisionFormat) CheckPage(int, uint64, uint64, bool) error { return nil }

func (f *fakeRevisionFormat) VerifySignature(_, _, _ []byte) bool { return true }

type fakeIdentity struct {
	public session.Identity
	pubErr error
	signed [][]byte
	signFn func(callIndex int, msg []byte) ([]byte, error)
}

func (f *fakeIdentity) GetPublicIdentity(context.Context) (session.Identity, error) {
	return f.public, f.pubErr
}

func (f *fakeIdentity) SignAsDevice(_ context.Context, message []byte) ([]byte, error) {
	idx := len(f.signed)
	f.signed = append(f.signed, bytes.Clone(message))
	if f.signFn != nil {
		return f.signFn(idx, message)
	}
	return append([]byte("sig:"), message...), nil
}

type cryptoSealCall struct {
	dataContext []byte
	plain       []byte
}

type fakeCrypto struct {
	calls  []cryptoSealCall
	sealFn func(callIndex int, dataContext, plain []byte) ([]byte, error)
}

func (f *fakeCrypto) SealData(_ context.Context, dataContext, plain []byte) ([]byte, error) {
	idx := len(f.calls)
	f.calls = append(f.calls, cryptoSealCall{
		dataContext: bytes.Clone(dataContext),
		plain:       bytes.Clone(plain),
	})
	if f.sealFn != nil {
		return f.sealFn(idx, dataContext, plain)
	}
	return append([]byte("wrapped:"), plain...), nil
}

func (f *fakeCrypto) OpenData(_ context.Context, _, sealed []byte) ([]byte, error) {
	return bytes.TrimPrefix(sealed, []byte("wrapped:")), nil
}

type seqReader struct {
	next      byte
	remaining int
	limited   bool
}

func newSeqReader() *seqReader {
	return &seqReader{next: 1}
}

func newLimitedSeqReader(limit int) *seqReader {
	return &seqReader{next: 1, remaining: limit, limited: true}
}

func (r *seqReader) Read(p []byte) (int, error) {
	if r.limited && r.remaining <= 0 {
		return 0, io.ErrUnexpectedEOF
	}
	n := len(p)
	if r.limited && n > r.remaining {
		n = r.remaining
	}
	for i := range n {
		p[i] = r.next
		r.next++
	}
	if r.limited {
		r.remaining -= n
	}
	if r.limited && n < len(p) {
		return n, io.ErrUnexpectedEOF
	}
	return n, nil
}

type batchHarness struct {
	sealer    *fakeBlobSealer
	blobs     *fakeBlobUploader
	revisions *fakeRevisionWriter
	format    *fakeRevisionFormat
	identity  *fakeIdentity
	crypto    *fakeCrypto
	random    *seqReader
	clock     *fakeClock
	run       *batchRun
}

type fakeClock struct{ now time.Time }

func (f *fakeClock) Now() time.Time { return f.now }

func (f *fakeClock) Wait(ctx context.Context, d time.Duration) error {
	f.now = f.now.Add(d)
	return ctx.Err()
}

func newBatchHarness() *batchHarness {
	vaultKey := [32]byte{1, 2, 3, 4}
	sealer := &fakeBlobSealer{}
	blobs := &fakeBlobUploader{}
	revisions := &fakeRevisionWriter{}
	format := &fakeRevisionFormat{}
	id := &fakeIdentity{public: session.Identity{DeviceSignKey: []byte("author-key")}}
	crypto := &fakeCrypto{}
	random := newSeqReader()
	clock := &fakeClock{now: time.Date(2026, time.November, 30, 9, 0, 0, 0, time.UTC)}
	run := &batchRun{
		deps: Deps{
			Sealer:    sealer,
			Metas:     syncformat.New(),
			Revisions: revisions,
			Format:    format,
			Blobs:     blobs,
			Identity:  id,
			Crypto:    crypto,
			Random:    random,
			Clock:     clock,
		},
		in: ports.CommitInput{
			Vault: transfer.Vault{
				ID:  []byte("vault-id-16bytes"),
				Key: vaultKey,
			},
		},
		author: []byte("author-key"),
	}
	return &batchHarness{
		sealer:    sealer,
		blobs:     blobs,
		revisions: revisions,
		format:    format,
		identity:  id,
		crypto:    crypto,
		random:    random,
		clock:     clock,
		run:       run,
	}
}

func TestBatchExecuteCommitsMultipleFilesAndRecordsMetadata(t *testing.T) {
	h := newBatchHarness()
	laterKey := [32]byte{9, 8, 7, 6}
	h.run.in.Vault.Later = []transfer.EpochKey{{Epoch: 2, Key: laterKey}}

	existingID := bytes.Repeat([]byte{0x44}, 16)
	parentRev := []byte("parent-rev-1")
	files := []transfer.File{
		{
			Path:       "notes/hello.md",
			Content:    []byte("# Hello"),
			ModifiedAt: 1000,
		},
		{
			FileID:        existingID,
			ParentRev:     parentRev,
			ParentVersion: 4,
			Path:          "assets/image.png",
			Content:       []byte{0x89, 0x50, 0x4e, 0x47},
			ModifiedAt:    2000,
		},
	}

	outcomes, err := h.run.execute(t.Context(), files)
	if err != nil {
		t.Fatalf("execute returned error: %v", err)
	}
	if len(outcomes) != 2 {
		t.Fatalf("len(outcomes) = %d, want 2", len(outcomes))
	}

	if !h.sealer.calls[0].isCompressible {
		t.Errorf("markdown file isCompressible = false, want true")
	}
	if h.sealer.calls[1].isCompressible {
		t.Errorf("binary file isCompressible = true, want false")
	}
	if !bytes.Equal(h.sealer.calls[1].fileID[:], existingID) {
		t.Errorf("second file did not reuse FileID")
	}

	if h.blobs.reserveCalls != 1 {
		t.Fatalf("reserveCalls = %d, want 1", h.blobs.reserveCalls)
	}
	if !bytes.Equal(h.blobs.reserveVaultID, h.run.in.Vault.ID) {
		t.Errorf("reserveVaultID = %x, want %x", h.blobs.reserveVaultID, h.run.in.Vault.ID)
	}
	wantBlob0 := append([]byte("sealed:"), files[0].Content...)
	wantBlob1 := append([]byte("sealed:"), files[1].Content...)
	if len(h.blobs.reserveSizes) != 2 || h.blobs.reserveSizes[0] != uint64(len(wantBlob0)) || h.blobs.reserveSizes[1] != uint64(len(wantBlob1)) {
		t.Errorf("reserveSizes = %v, want [%d %d]", h.blobs.reserveSizes, len(wantBlob0), len(wantBlob1))
	}
	slices.SortFunc(h.blobs.puts, func(a, b putCall) int { return strings.Compare(a.url, b.url) })
	if len(h.blobs.puts) != 2 || !bytes.Equal(h.blobs.puts[0].body, wantBlob0) || !bytes.Equal(h.blobs.puts[1].body, wantBlob1) {
		t.Errorf("uploaded blobs did not match sealed bytes")
	}

	if len(h.format.messages) != 2 || len(h.format.messages[0].BlobID) == 0 || len(h.format.messages[1].BlobID) == 0 {
		t.Errorf("revisions were signed without BlobID set")
	}
	if len(h.revisions.calls) != 1 || len(h.revisions.calls[0].revisions) != 2 {
		t.Fatalf("unexpected commit calls: %d", len(h.revisions.calls))
	}

	rev0 := h.revisions.calls[0].revisions[0]
	rev1 := h.revisions.calls[0].revisions[1]
	if rev0.Epoch != 2 || rev1.Epoch != 2 {
		t.Errorf("epochs = (%d, %d), want (2, 2)", rev0.Epoch, rev1.Epoch)
	}
	if rev0.FileVersion != 1 || rev1.FileVersion != 5 {
		t.Errorf("file versions = (%d, %d), want (1, 5)", rev0.FileVersion, rev1.FileVersion)
	}
	if !bytes.Equal(rev1.ParentID, parentRev) {
		t.Errorf("rev1.ParentID = %x, want %x", rev1.ParentID, parentRev)
	}
	if rev0.IsDeleted || rev1.IsDeleted {
		t.Errorf("expected IsDeleted = false")
	}
	if !bytes.Equal(rev0.PathHash, note.HashPath(h.run.in.Vault.Key, "notes/hello.md")) {
		t.Errorf("rev0.PathHash mismatch")
	}
	if !bytes.Equal(rev0.AuthorKey, h.run.author) {
		t.Errorf("rev0.AuthorKey = %x, want %x", rev0.AuthorKey, h.run.author)
	}
	if len(rev0.Signature) == 0 || len(rev1.Signature) == 0 {
		t.Errorf("revisions missing signature")
	}

	meta0, err := syncformat.New().OpenVaultMeta(laterKey, h.run.in.Vault.ID, rev0.FileID, rev0.EncryptedMeta)
	if err != nil {
		t.Fatalf("OpenMeta(rev0): %v", err)
	}
	if meta0.Path != "notes/hello.md" || meta0.Size != int64(len(files[0].Content)) || meta0.MTime != 1000 || meta0.Kind != note.KindMarkdown || meta0.Hash != note.Hash(files[0].Content) {
		t.Errorf("meta0 = %+v, unexpected fields", meta0)
	}

	wantCtx0 := note.GetRecordKeyContext(h.run.in.Vault.ID, rev0.FileID)
	if !bytes.Equal(h.crypto.calls[0].dataContext, wantCtx0) || !bytes.Equal(h.crypto.calls[0].plain, meta0.Key) {
		t.Errorf("crypto SealData received unexpected context or key")
	}

	sum0 := sha256.Sum256(wantBlob0)
	if outcomes[0].Status != transfer.Committed || outcomes[1].Status != transfer.Committed {
		t.Errorf("statuses = (%v, %v), want Committed", outcomes[0].Status, outcomes[1].Status)
	}
	if outcomes[0].Path != "notes/hello.md" || !bytes.Equal(outcomes[0].RevID, []byte{0x90, 1}) {
		t.Errorf("outcome[0] = %+v", outcomes[0])
	}
	rec0 := outcomes[0].Record
	if rec0.BaseHash != meta0.Hash || !bytes.Equal(rec0.HeadRev, []byte{0x90, 1}) || !bytes.Equal(rec0.BlobID, []byte{1, 0xbb}) ||
		!bytes.Equal(rec0.BlobHash, sum0[:]) || rec0.BlobSize != uint64(len(wantBlob0)) || rec0.Version != 1 {
		t.Errorf("record[0] = %+v", rec0)
	}
	if outcomes[1].Record.Version != 5 || outcomes[1].Record.Kind != note.KindBinary {
		t.Errorf("record[1] = %+v", outcomes[1].Record)
	}
}

func TestBatchExecuteNormalizesThePathToNFC(t *testing.T) {
	h := newBatchHarness()

	if _, err := h.run.execute(t.Context(), []transfer.File{{Path: "Cafe\u0301.md", Content: []byte("tea")}}); err != nil {
		t.Fatal(err)
	}

	revision := h.revisions.calls[0].revisions[0]
	meta, err := syncformat.New().OpenVaultMeta(h.run.in.Vault.Key, h.run.in.Vault.ID, revision.FileID, revision.EncryptedMeta)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Path != "Caf\u00e9.md" {
		t.Errorf("meta path = %q, want the composed form", meta.Path)
	}
}

func TestBatchExecuteUsesANewKeyForEachRevision(t *testing.T) {
	h := newBatchHarness()
	files := []transfer.File{{Path: "a.md", Content: []byte("same")}, {Path: "b.md", Content: []byte("same")}}

	if _, err := h.run.execute(t.Context(), files); err != nil {
		t.Fatal(err)
	}

	if len(h.sealer.calls) != 2 || h.sealer.calls[0].key == h.sealer.calls[1].key {
		t.Errorf("seal calls = %+v, want two bodies with two keys", h.sealer.calls)
	}
}

func TestBatchExecuteReturnsErrorsWithoutTheTextOfTheNoteAndTheVaultKey(t *testing.T) {
	boom := errors.New("the server is away")
	for name, fail := range map[string]func(h *batchHarness){
		"seal": func(h *batchHarness) {
			h.sealer.sealFn = func(int, [32]byte, [16]byte, []byte, bool) ([]byte, error) { return nil, boom }
		},
		"reserve": func(h *batchHarness) {
			h.blobs.reserveFn = func([]byte, []uint64) ([]transfer.BlobReservation, error) { return nil, boom }
		},
		"upload": func(h *batchHarness) { h.blobs.putFn = func(int, string, []byte) error { return boom } },
		"commit": func(h *batchHarness) {
			h.revisions.commitFn = func(int, []byte, []*note.Revision) (note.CommitResult, error) { return note.CommitResult{}, boom }
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newBatchHarness()
			fail(h)

			_, err := h.run.execute(t.Context(), []transfer.File{{Path: "Shopping list.md", Content: []byte("milk")}})

			if !errors.Is(err, boom) {
				t.Fatalf("error = %v, want %v", err, boom)
			}
			if text := err.Error(); strings.Contains(text, "milk") || strings.Contains(text, hex.EncodeToString(h.run.in.Vault.Key[:])) {
				t.Errorf("error = %q, want neither the text of the note nor the key of the vault", text)
			}
		})
	}
}

func TestBatchExecuteEmptyFilesSkipsUploadAndCommit(t *testing.T) {
	h := newBatchHarness()
	outcomes, err := h.run.execute(t.Context(), nil)
	if err != nil {
		t.Fatalf("execute returned error: %v", err)
	}
	if len(outcomes) != 0 {
		t.Fatalf("len(outcomes) = %d, want 0", len(outcomes))
	}
	if h.blobs.reserveCalls != 0 || len(h.revisions.calls) != 0 {
		t.Errorf("expected zero blob and revision calls")
	}
}

func TestCommitRevisionsCommitsManyNotesInBatchesInTheOrderOfTheInput(t *testing.T) {
	h := newBatchHarness()
	files := make([]transfer.File, 2*note.BatchFiles+5)
	for i := range files {
		files[i] = transfer.File{Path: fmt.Sprintf("n%03d.md", i), Content: []byte("note")}
	}

	outcomes, err := NewCommitRevisions(h.run.deps).Execute(t.Context(), ports.CommitInput{Vault: h.run.in.Vault, Files: files})

	if err != nil || len(outcomes) != len(files) {
		t.Fatalf("%d outcomes, error %v, want %d", len(outcomes), err, len(files))
	}
	for i, outcome := range outcomes {
		if outcome.Status != transfer.Committed || outcome.Path != files[i].Path {
			t.Fatalf("outcome %d = %+v, want %s committed", i, outcome, files[i].Path)
		}
	}
	if h.blobs.reserveCalls != 3 || len(h.revisions.calls) != 3 {
		t.Errorf("reservations = %d and commits = %d, want 3 of each", h.blobs.reserveCalls, len(h.revisions.calls))
	}
}

func TestBatchExecuteHandlesTooLargeFiles(t *testing.T) {
	t.Run("all too large skips upload and commit", func(t *testing.T) {
		h := newBatchHarness()
		h.sealer.sealFn = func(int, [32]byte, [16]byte, []byte, bool) ([]byte, error) {
			return nil, transfer.ErrBlobTooLarge
		}
		outcomes, err := h.run.execute(t.Context(), []transfer.File{{Path: "big.bin", Content: []byte("x")}})
		if err != nil {
			t.Fatalf("execute returned error: %v", err)
		}
		if len(outcomes) != 1 || outcomes[0].Status != transfer.TooLarge || outcomes[0].Path != "big.bin" {
			t.Fatalf("outcomes = %+v, want TooLarge for big.bin", outcomes)
		}
		if h.blobs.reserveCalls != 0 || len(h.revisions.calls) != 0 {
			t.Errorf("expected no reserve or commit calls")
		}
	})

	t.Run("mixed too large preserves outcome indices", func(t *testing.T) {
		h := newBatchHarness()
		h.sealer.sealFn = func(idx int, _ [32]byte, _ [16]byte, plain []byte, _ bool) ([]byte, error) {
			if idx == 1 {
				return nil, transfer.ErrBlobTooLarge
			}
			return append([]byte("s:"), plain...), nil
		}
		files := []transfer.File{
			{Path: "a.md", Content: []byte("a")},
			{Path: "big.bin", Content: []byte("b")},
			{Path: "c.txt", Content: []byte("c")},
		}
		outcomes, err := h.run.execute(t.Context(), files)
		if err != nil {
			t.Fatalf("execute returned error: %v", err)
		}
		if outcomes[0].Status != transfer.Committed || outcomes[0].Path != "a.md" {
			t.Errorf("outcomes[0] = %+v, want Committed a.md", outcomes[0])
		}
		if outcomes[1].Status != transfer.TooLarge || outcomes[1].Path != "big.bin" {
			t.Errorf("outcomes[1] = %+v, want TooLarge big.bin", outcomes[1])
		}
		if outcomes[2].Status != transfer.Committed || outcomes[2].Path != "c.txt" {
			t.Errorf("outcomes[2] = %+v, want Committed c.txt", outcomes[2])
		}
	})
}

func TestBatchSealErrors(t *testing.T) {
	t.Run("invalid path", func(t *testing.T) {
		h := newBatchHarness()
		_, err := h.run.execute(t.Context(), []transfer.File{{Path: "../outside.md", Content: []byte("x")}})
		if !errors.Is(err, note.ErrInvalidPath) {
			t.Fatalf("err = %v, want ErrInvalidPath", err)
		}
	})

	t.Run("random fails generating file ID", func(t *testing.T) {
		h := newBatchHarness()
		h.run.deps.Random = newLimitedSeqReader(8)
		_, err := h.run.execute(t.Context(), []transfer.File{{Path: "a.md", Content: []byte("x")}})
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("err = %v, want ErrUnexpectedEOF", err)
		}
	})

	t.Run("random fails generating revision key", func(t *testing.T) {
		h := newBatchHarness()
		h.run.deps.Random = newLimitedSeqReader(16 + 10)
		_, err := h.run.execute(t.Context(), []transfer.File{{Path: "a.md", Content: []byte("x")}})
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("err = %v, want ErrUnexpectedEOF", err)
		}
	})

	t.Run("random fails generating metadata nonce", func(t *testing.T) {
		h := newBatchHarness()
		h.run.deps.Random = newLimitedSeqReader(16 + 32 + 4)
		_, err := h.run.execute(t.Context(), []transfer.File{{Path: "a.md", Content: []byte("x")}})
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("err = %v, want ErrUnexpectedEOF", err)
		}
	})

	t.Run("sealer error stops batch", func(t *testing.T) {
		h := newBatchHarness()
		boom := errors.New("seal failed")
		h.sealer.sealFn = func(int, [32]byte, [16]byte, []byte, bool) ([]byte, error) {
			return nil, boom
		}
		_, err := h.run.execute(t.Context(), []transfer.File{{Path: "a.md", Content: []byte("x")}})
		if !errors.Is(err, boom) {
			t.Fatalf("err = %v, want %v", err, boom)
		}
	})

	t.Run("crypto SealData error stops batch", func(t *testing.T) {
		h := newBatchHarness()
		boom := errors.New("crypto failed")
		h.crypto.sealFn = func(int, []byte, []byte) ([]byte, error) {
			return nil, boom
		}
		_, err := h.run.execute(t.Context(), []transfer.File{{Path: "a.md", Content: []byte("x")}})
		if !errors.Is(err, boom) {
			t.Fatalf("err = %v, want %v", err, boom)
		}
	})
}

func TestBatchSealMetaSharedFolder(t *testing.T) {
	shareKey := [32]byte{0xaa, 0xbb, 0xcc}
	shareID := []byte("share-root-id-16")

	t.Run("seals relative path under share key", func(t *testing.T) {
		h := newBatchHarness()
		h.run.in.Shares = []share.Root{{
			ID:     shareID,
			Folder: "team",
			Epoch:  3,
			Keys:   share.Keys{}.Add(3, shareKey),
		}}
		outcomes, err := h.run.execute(t.Context(), []transfer.File{{Path: "team/sub/doc.md", Content: []byte("hi"), ModifiedAt: 500}})
		if err != nil {
			t.Fatalf("execute returned error: %v", err)
		}
		if outcomes[0].Status != transfer.Committed {
			t.Fatalf("status = %v, want Committed", outcomes[0].Status)
		}
		rev := h.revisions.calls[0].revisions[0]
		if !bytes.Equal(rev.ShareRootID, shareID) || rev.Epoch != 3 {
			t.Fatalf("share fields = (%x, %d), want (%x, 3)", rev.ShareRootID, rev.Epoch, shareID)
		}
		meta, err := syncformat.New().OpenShareMeta(shareKey, shareID, rev.FileID, 3, rev.EncryptedMeta)
		if err != nil {
			t.Fatalf("share.OpenMeta: %v", err)
		}
		if meta.Path != "sub/doc.md" {
			t.Errorf("meta.Path = %q, want %q", meta.Path, "sub/doc.md")
		}
	})

	t.Run("seals a file of a closed share as a file of the vault", func(t *testing.T) {
		h := newBatchHarness()
		h.run.in.Shares = []share.Root{{
			ID: shareID, Folder: "team", Epoch: 3, Keys: share.Keys{}.Add(3, shareKey), IsClosed: true,
		}}
		if _, err := h.run.execute(t.Context(), []transfer.File{{Path: "team/doc.md", Content: []byte("hi"), ModifiedAt: 500}}); err != nil {
			t.Fatalf("execute returned error: %v", err)
		}
		rev := h.revisions.calls[0].revisions[0]
		if rev.ShareRootID != nil || rev.Epoch != 0 {
			t.Errorf("share fields = (%x, %d), want none", rev.ShareRootID, rev.Epoch)
		}
		meta, err := syncformat.New().OpenVaultMeta(h.run.in.Vault.Key, h.run.in.Vault.ID, rev.FileID, rev.EncryptedMeta)
		if err != nil || meta.Path != "team/doc.md" {
			t.Errorf("meta = (%+v, %v), want team/doc.md under the key of the vault", meta, err)
		}
	})

	t.Run("missing share epoch key returns errNoShareKey", func(t *testing.T) {
		h := newBatchHarness()
		h.run.in.Shares = []share.Root{{
			ID:     shareID,
			Folder: "team",
			Epoch:  4,
			Keys:   share.Keys{}.Add(3, shareKey),
		}}
		_, err := h.run.execute(t.Context(), []transfer.File{{Path: "team/doc.md", Content: []byte("hi")}})
		if !errors.Is(err, errNoShareKey) {
			t.Fatalf("err = %v, want errNoShareKey", err)
		}
	})
}

func TestBatchUploadErrors(t *testing.T) {
	t.Run("reserve error", func(t *testing.T) {
		h := newBatchHarness()
		boom := errors.New("reserve failed")
		h.blobs.reserveFn = func([]byte, []uint64) ([]transfer.BlobReservation, error) {
			return nil, boom
		}
		_, err := h.run.execute(t.Context(), []transfer.File{{Path: "a.md", Content: []byte("x")}})
		if !errors.Is(err, boom) {
			t.Fatalf("err = %v, want %v", err, boom)
		}
		if len(h.revisions.calls) != 0 {
			t.Errorf("expected no commit calls after reserve error")
		}
	})

	t.Run("reservation count mismatch", func(t *testing.T) {
		h := newBatchHarness()
		h.blobs.reserveFn = func([]byte, []uint64) ([]transfer.BlobReservation, error) {
			return []transfer.BlobReservation{{ID: []byte{1}, URL: "u1"}}, nil
		}
		files := []transfer.File{
			{Path: "a.md", Content: []byte("x")},
			{Path: "b.md", Content: []byte("y")},
		}
		_, err := h.run.execute(t.Context(), files)
		if err == nil {
			t.Fatal("expected error for mismatched reservation count")
		}
		if len(h.blobs.puts) != 0 {
			t.Errorf("expected no PutBlob calls on reservation mismatch")
		}
	})

	t.Run("PutBlob error", func(t *testing.T) {
		h := newBatchHarness()
		boom := errors.New("put failed")
		h.blobs.putFn = func(int, string, []byte) error { return boom }
		_, err := h.run.execute(t.Context(), []transfer.File{{Path: "a.md", Content: []byte("x")}})
		if !errors.Is(err, boom) {
			t.Fatalf("err = %v, want %v", err, boom)
		}
		if len(h.identity.signed) != 0 {
			t.Errorf("expected no signing after PutBlob error")
		}
	})

	t.Run("SignAsDevice error", func(t *testing.T) {
		h := newBatchHarness()
		boom := errors.New("sign failed")
		h.identity.signFn = func(int, []byte) ([]byte, error) { return nil, boom }
		_, err := h.run.execute(t.Context(), []transfer.File{{Path: "a.md", Content: []byte("x")}})
		if !errors.Is(err, boom) {
			t.Fatalf("err = %v, want %v", err, boom)
		}
		if len(h.revisions.calls) != 0 {
			t.Errorf("expected no commit calls after sign error")
		}
	})
}

func TestBatchCommitConflictsAndRetries(t *testing.T) {
	t.Run("retries remaining items after partial conflict", func(t *testing.T) {
		h := newBatchHarness()
		id0 := bytes.Repeat([]byte{0x10}, 16)
		id1 := bytes.Repeat([]byte{0x20}, 16)
		id2 := bytes.Repeat([]byte{0x30}, 16)
		head1 := &note.StoredRevision{ID: []byte("head-1")}

		h.revisions.commitFn = func(callIdx int, _ []byte, revs []*note.Revision) (note.CommitResult, error) {
			if callIdx == 0 {
				if len(revs) != 3 {
					t.Errorf("first commit had %d revs, want 3", len(revs))
				}
				return note.CommitResult{
					IsCommitted: false,
					Conflicts: []note.RevisionConflict{
						{FileID: id1, Kind: note.ConflictParentMismatch, Head: head1},
					},
				}, nil
			}
			if len(revs) != 2 {
				t.Errorf("second commit had %d revs, want 2", len(revs))
			}
			return note.CommitResult{
				IsCommitted: true,
				Revisions: []*note.StoredRevision{
					{ID: []byte("rev-0"), Revision: revs[0]},
					{ID: []byte("rev-2"), Revision: revs[1]},
				},
			}, nil
		}

		files := []transfer.File{
			{FileID: id0, Path: "a.md", Content: []byte("a")},
			{FileID: id1, Path: "b.md", Content: []byte("b")},
			{FileID: id2, Path: "c.md", Content: []byte("c")},
		}
		outcomes, err := h.run.execute(t.Context(), files)
		if err != nil {
			t.Fatalf("execute returned error: %v", err)
		}
		if len(h.revisions.calls) != 2 {
			t.Fatalf("commit calls = %d, want 2", len(h.revisions.calls))
		}
		if outcomes[0].Status != transfer.Committed || !bytes.Equal(outcomes[0].RevID, []byte("rev-0")) {
			t.Errorf("outcomes[0] = %+v", outcomes[0])
		}
		if outcomes[1].Status != transfer.ParentMismatch || outcomes[1].Head != head1 {
			t.Errorf("outcomes[1] = %+v", outcomes[1])
		}
		if outcomes[2].Status != transfer.Committed || !bytes.Equal(outcomes[2].RevID, []byte("rev-2")) {
			t.Errorf("outcomes[2] = %+v", outcomes[2])
		}
	})

	t.Run("all items conflicted finishes without second commit", func(t *testing.T) {
		h := newBatchHarness()
		id0 := bytes.Repeat([]byte{0x11}, 16)
		id1 := bytes.Repeat([]byte{0x22}, 16)
		existing := bytes.Repeat([]byte{0x99}, 16)

		h.revisions.commitFn = func(_ int, _ []byte, _ []*note.Revision) (note.CommitResult, error) {
			return note.CommitResult{
				IsCommitted: false,
				Conflicts: []note.RevisionConflict{
					{FileID: id0, Kind: note.ConflictShareEpoch},
					{FileID: id1, Kind: note.ConflictPathTaken, ExistingFileID: existing},
				},
			}, nil
		}
		outcomes, err := h.run.execute(t.Context(), []transfer.File{
			{FileID: id0, Path: "a.md", Content: []byte("a")},
			{FileID: id1, Path: "b.md", Content: []byte("b")},
		})
		if err != nil {
			t.Fatalf("execute returned error: %v", err)
		}
		if len(h.revisions.calls) != 1 {
			t.Fatalf("commit calls = %d, want 1", len(h.revisions.calls))
		}
		if outcomes[0].Status != transfer.StaleEpoch {
			t.Errorf("outcomes[0].Status = %v, want StaleEpoch", outcomes[0].Status)
		}
		if outcomes[1].Status != transfer.PathTaken || !bytes.Equal(outcomes[1].ExistingFileID, existing) {
			t.Errorf("outcomes[1] = %+v", outcomes[1])
		}
	})
}

func TestBatchCommitProtocolErrors(t *testing.T) {
	t.Run("commit RPC error", func(t *testing.T) {
		h := newBatchHarness()
		boom := errors.New("rpc failed")
		h.revisions.commitFn = func(int, []byte, []*note.Revision) (note.CommitResult, error) {
			return note.CommitResult{}, boom
		}
		_, err := h.run.execute(t.Context(), []transfer.File{{Path: "a.md", Content: []byte("a")}})
		if !errors.Is(err, boom) {
			t.Fatalf("err = %v, want %v", err, boom)
		}
	})

	t.Run("committed response with wrong revision count", func(t *testing.T) {
		h := newBatchHarness()
		h.revisions.commitFn = func(int, []byte, []*note.Revision) (note.CommitResult, error) {
			return note.CommitResult{IsCommitted: true, Revisions: nil}, nil
		}
		_, err := h.run.execute(t.Context(), []transfer.File{{Path: "a.md", Content: []byte("a")}})
		if !errors.Is(err, errUnexpectedAnswer) {
			t.Fatalf("err = %v, want errUnexpectedAnswer", err)
		}
	})

	t.Run("uncommitted response with empty conflicts", func(t *testing.T) {
		h := newBatchHarness()
		h.revisions.commitFn = func(int, []byte, []*note.Revision) (note.CommitResult, error) {
			return note.CommitResult{IsCommitted: false, Conflicts: nil}, nil
		}
		_, err := h.run.execute(t.Context(), []transfer.File{{Path: "a.md", Content: []byte("a")}})
		if !errors.Is(err, errUnexpectedAnswer) {
			t.Fatalf("err = %v, want errUnexpectedAnswer", err)
		}
	})

	t.Run("uncommitted response with unmatched conflict FileID", func(t *testing.T) {
		h := newBatchHarness()
		h.revisions.commitFn = func(int, []byte, []*note.Revision) (note.CommitResult, error) {
			return note.CommitResult{
				IsCommitted: false,
				Conflicts:   []note.RevisionConflict{{FileID: []byte("other-file"), Kind: note.ConflictParentMismatch}},
			}, nil
		}
		_, err := h.run.execute(t.Context(), []transfer.File{{Path: "a.md", Content: []byte("a")}})
		if !errors.Is(err, errUnexpectedAnswer) {
			t.Fatalf("err = %v, want errUnexpectedAnswer", err)
		}
	})
}

func TestSettleClashCases(t *testing.T) {
	h := newBatchHarness()
	laterKey := [32]byte{0x55, 0x66}
	h.run.in.Vault.Later = []transfer.EpochKey{{Epoch: 2, Key: laterKey}}
	fileID := bytes.Repeat([]byte{0x77}, 16)

	sealHead := func(key [32]byte, epoch uint32, path string) *note.StoredRevision {
		t.Helper()
		enc, err := syncformat.New().SealVaultMeta(newSeqReader(), key, h.run.in.Vault.ID, fileID, note.Meta{Path: path})
		if err != nil {
			t.Fatalf("SealMeta: %v", err)
		}
		return &note.StoredRevision{
			ID: []byte("h1"),
			Revision: &note.Revision{
				FileID:        fileID,
				Epoch:         epoch,
				EncryptedMeta: enc,
			},
		}
	}

	t.Run("non-PathTaken stays unchanged", func(t *testing.T) {
		got := h.run.settleClash(ports.CommitOutcome{Path: "Note.md", Status: transfer.ParentMismatch, Head: sealHead(h.run.in.Vault.Key, 0, "note.md")})
		if got.Status != transfer.ParentMismatch {
			t.Errorf("status = %v, want ParentMismatch", got.Status)
		}
	})

	t.Run("nil Head stays PathTaken", func(t *testing.T) {
		got := h.run.settleClash(ports.CommitOutcome{Path: "Note.md", Status: transfer.PathTaken, Head: nil})
		if got.Status != transfer.PathTaken {
			t.Errorf("status = %v, want PathTaken", got.Status)
		}
	})

	t.Run("unknown epoch stays PathTaken", func(t *testing.T) {
		got := h.run.settleClash(ports.CommitOutcome{Path: "Note.md", Status: transfer.PathTaken, Head: sealHead(laterKey, 99, "note.md")})
		if got.Status != transfer.PathTaken {
			t.Errorf("status = %v, want PathTaken", got.Status)
		}
	})

	t.Run("corrupted metadata stays PathTaken", func(t *testing.T) {
		head := &note.StoredRevision{ID: []byte("h1"), Revision: &note.Revision{FileID: fileID, Epoch: 0, EncryptedMeta: []byte("bad")}}
		got := h.run.settleClash(ports.CommitOutcome{Path: "Note.md", Status: transfer.PathTaken, Head: head})
		if got.Status != transfer.PathTaken {
			t.Errorf("status = %v, want PathTaken", got.Status)
		}
	})

	t.Run("exact same path stays PathTaken", func(t *testing.T) {
		got := h.run.settleClash(ports.CommitOutcome{Path: "Note.md", Status: transfer.PathTaken, Head: sealHead(h.run.in.Vault.Key, 0, "Note.md")})
		if got.Status != transfer.PathTaken {
			t.Errorf("status = %v, want PathTaken", got.Status)
		}
	})

	t.Run("case-only difference becomes CaseClash on epoch 0", func(t *testing.T) {
		got := h.run.settleClash(ports.CommitOutcome{Path: "Note.md", Status: transfer.PathTaken, Head: sealHead(h.run.in.Vault.Key, 0, "note.md")})
		if got.Status != transfer.CaseClash {
			t.Errorf("status = %v, want CaseClash", got.Status)
		}
	})

	t.Run("case-only difference becomes CaseClash on later epoch", func(t *testing.T) {
		got := h.run.settleClash(ports.CommitOutcome{Path: "Note.md", Status: transfer.PathTaken, Head: sealHead(laterKey, 2, "note.md")})
		if got.Status != transfer.CaseClash {
			t.Errorf("status = %v, want CaseClash", got.Status)
		}
	})
}

func TestBatchExecuteReportsAPathThatDiffersInCaseOnlyAsACaseClash(t *testing.T) {
	h := newBatchHarness()
	existing := bytes.Repeat([]byte{0x99}, 16)
	sealed, err := syncformat.New().SealVaultMeta(newSeqReader(), h.run.in.Vault.Key, h.run.in.Vault.ID, existing, note.Meta{Path: "Plan.md"})
	if err != nil {
		t.Fatal(err)
	}
	head := &note.StoredRevision{ID: []byte("head"), Revision: &note.Revision{FileID: existing, EncryptedMeta: sealed}}
	h.revisions.commitFn = func(_ int, _ []byte, revisions []*note.Revision) (note.CommitResult, error) {
		return note.CommitResult{Conflicts: []note.RevisionConflict{{FileID: revisions[0].FileID, Kind: note.ConflictPathTaken, Head: head, ExistingFileID: existing}}}, nil
	}

	outcomes, err := h.run.execute(t.Context(), []transfer.File{{Path: "plan.md", Content: []byte("coffee")}})

	if err != nil {
		t.Fatal(err)
	}
	if outcomes[0].Status != transfer.CaseClash || outcomes[0].Head != head || !bytes.Equal(outcomes[0].ExistingFileID, existing) {
		t.Errorf("outcome = %+v, want CaseClash with the file at Plan.md", outcomes[0])
	}
}

func TestGetStatusMapsConflictKinds(t *testing.T) {
	if got := getStatus(note.ConflictPathTaken); got != transfer.PathTaken {
		t.Errorf("ConflictPathTaken -> %v, want PathTaken", got)
	}
	if got := getStatus(note.ConflictShareEpoch); got != transfer.StaleEpoch {
		t.Errorf("ConflictShareEpoch -> %v, want StaleEpoch", got)
	}
	if got := getStatus(note.ConflictParentMismatch); got != transfer.ParentMismatch {
		t.Errorf("ConflictParentMismatch -> %v, want ParentMismatch", got)
	}
	if got := getStatus(note.ConflictKind(99)); got != transfer.ParentMismatch {
		t.Errorf("unknown ConflictKind -> %v, want ParentMismatch", got)
	}
}

func TestBatchExecuteSkipsAFileTheStorageRejectsAndCommitsTheOthers(t *testing.T) {
	h := newBatchHarness()
	rejection := transfer.StorageError{Status: 400, Code: "InvalidRequest", Cause: errors.New("upload a blob: the storage answered 400 InvalidRequest")}
	h.blobs.putFn = func(_ int, url string, _ []byte) error {
		if url == "https://blobs.example/b" {
			return rejection
		}
		return nil
	}
	files := []transfer.File{
		{Path: "Groceries.md", Content: []byte("milk")},
		{Path: "Scan.pdf", Content: []byte("%PDF-1.7")},
		{Path: "Recipes/Bread.md", Content: []byte("flour")},
	}

	outcomes, err := h.run.execute(t.Context(), files)

	if err != nil {
		t.Fatalf("execute: %v, want the batch committed without the rejected file", err)
	}
	if outcomes[1].Status != transfer.StorageRejected || !errors.Is(outcomes[1].Failure, rejection) {
		t.Errorf("outcome of Scan.pdf = %v with failure %v, want StorageRejected with the answer of the storage", outcomes[1].Status, outcomes[1].Failure)
	}
	if outcomes[0].Status != transfer.Committed || outcomes[2].Status != transfer.Committed {
		t.Errorf("outcomes of the other files = %v and %v, want both committed", outcomes[0].Status, outcomes[2].Status)
	}
	if len(h.revisions.calls) != 1 || len(h.revisions.calls[0].revisions) != 2 {
		t.Fatalf("commits = %+v, want one commit of the two stored files", h.revisions.calls)
	}
	if h.blobs.reserveCalls != 1 {
		t.Errorf("reservations = %d, want the one of the batch", h.blobs.reserveCalls)
	}
}

func TestBatchExecuteReservesABlobAgainWhenItsURLExpiresBeforeItsUpload(t *testing.T) {
	h := newBatchHarness()
	expiresAt := h.clock.now.Add(10 * time.Minute)
	h.blobs.reserveFn = func(_ []byte, sizes []uint64) ([]transfer.BlobReservation, error) {
		if len(sizes) == 1 {
			return []transfer.BlobReservation{{ID: []byte("renewed"), URL: "https://blobs.example/renewed", Size: sizes[0], ExpiresAt: h.clock.now.Add(time.Hour)}}, nil
		}
		return []transfer.BlobReservation{
			{ID: []byte("first"), URL: "https://blobs.example/a", Size: sizes[0], ExpiresAt: expiresAt},
			{ID: []byte("second"), URL: "https://blobs.example/b", Size: sizes[1], ExpiresAt: h.clock.now.Add(4 * time.Minute)},
		}, nil
	}
	files := []transfer.File{{Path: "Groceries.md", Content: []byte("milk")}, {Path: "Recipes/Bread.md", Content: []byte("flour")}}

	outcomes, err := h.run.execute(t.Context(), files)

	if err != nil {
		t.Fatal(err)
	}
	if len(h.blobs.puts) != 2 || !slices.ContainsFunc(h.blobs.puts, func(put putCall) bool { return put.url == "https://blobs.example/renewed" }) {
		t.Fatalf("puts = %+v, want the second body sent to the URL of a new reservation", h.blobs.puts)
	}
	if got := h.revisions.calls[0].revisions[1].BlobID; string(got) != "renewed" {
		t.Errorf("blob of the second revision = %q, want the renewed one", got)
	}
	if outcomes[1].Status != transfer.Committed {
		t.Errorf("outcome = %v, want committed", outcomes[1].Status)
	}
}

func TestBatchExecuteReservesAgainAfterTheStorageDeniesAnExpiredURL(t *testing.T) {
	h := newBatchHarness()
	expiresAt := h.clock.now.Add(10 * time.Minute)
	h.blobs.reserveFn = func(_ []byte, sizes []uint64) ([]transfer.BlobReservation, error) {
		if h.blobs.reserveCalls > 1 {
			return []transfer.BlobReservation{{ID: []byte("renewed"), URL: "https://blobs.example/renewed", Size: sizes[0], ExpiresAt: h.clock.now.Add(time.Hour)}}, nil
		}
		return []transfer.BlobReservation{{ID: []byte("first"), URL: "https://blobs.example/a", Size: sizes[0], ExpiresAt: expiresAt}}, nil
	}
	h.blobs.putFn = func(callIndex int, _ string, _ []byte) error {
		if callIndex == 0 {
			h.clock.now = expiresAt
			return transfer.StorageError{Status: 403, Code: "AccessDenied", Cause: nil}
		}
		return nil
	}

	outcomes, err := h.run.execute(t.Context(), []transfer.File{{Path: "Groceries.md", Content: []byte("milk")}})

	if err != nil {
		t.Fatal(err)
	}
	if outcomes[0].Status != transfer.Committed || h.blobs.reserveCalls != 2 {
		t.Errorf("outcome = %v after %d reservations, want committed after a second reservation", outcomes[0].Status, h.blobs.reserveCalls)
	}
}

func TestBatchExecuteSkipsAFileWhoseUsableURLTheStorageDenies(t *testing.T) {
	h := newBatchHarness()
	h.blobs.putFn = func(int, string, []byte) error {
		return transfer.StorageError{Status: 403, Code: "AccessDenied", Cause: nil}
	}

	outcomes, err := h.run.execute(t.Context(), []transfer.File{{Path: "Groceries.md", Content: []byte("milk")}})

	if err != nil {
		t.Fatal(err)
	}
	if outcomes[0].Status != transfer.StorageRejected || h.blobs.reserveCalls != 1 || len(h.revisions.calls) != 0 {
		t.Errorf("outcome = %v, reservations = %d, commits = %d, want the file skipped with no new reservation and no commit",
			outcomes[0].Status, h.blobs.reserveCalls, len(h.revisions.calls))
	}
}

func TestSettleClashKeepsPathTakenIfTheHeadHasNoRevision(t *testing.T) {
	run := batchRun{}
	outcome := run.settleClash(ports.CommitOutcome{
		Path:   "note.md",
		Status: transfer.PathTaken,
		Head:   &note.StoredRevision{ID: []byte{1}},
	})
	if outcome.Status != transfer.PathTaken {
		t.Errorf("status = %v, want PathTaken", outcome.Status)
	}
}

func TestBatchUpload_SendsEightBodiesAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var started atomic.Int32
		release := make(chan struct{})
		ended := make(chan error, 1)
		go func() {
			_, err := putAll(t.Context(), 10, func(context.Context, int) error {
				started.Add(1)
				<-release
				return nil
			})
			ended <- err
		}()

		synctest.Wait()
		if got := started.Load(); got != 8 {
			t.Errorf("bodies on their way = %d, want 8 of 10", got)
		}
		close(release)
		if err := <-ended; err != nil || started.Load() != 10 {
			t.Errorf("sent %d bodies with the error %v, want all 10", started.Load(), err)
		}
	})
}
