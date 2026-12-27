package commit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

type moveOpenCall struct {
	dataContext []byte
	sealed      []byte
}

type fakeMoveCrypto struct {
	openCalls []moveOpenCall
	openFn    func(callIndex int, dataContext, sealed []byte) ([]byte, error)
}

func (f *fakeMoveCrypto) SealData(_ context.Context, _, plain []byte) ([]byte, error) {
	return append([]byte("wrapped:"), plain...), nil
}

func (f *fakeMoveCrypto) OpenData(_ context.Context, dataContext, sealed []byte) ([]byte, error) {
	idx := len(f.openCalls)
	f.openCalls = append(f.openCalls, moveOpenCall{
		dataContext: bytes.Clone(dataContext),
		sealed:      bytes.Clone(sealed),
	})
	if f.openFn != nil {
		return f.openFn(idx, dataContext, sealed)
	}
	return bytes.TrimPrefix(sealed, []byte("wrapped:")), nil
}

type moveHarness struct {
	revisions *fakeRevisionWriter
	format    *fakeRevisionFormat
	identity  *fakeIdentity
	crypto    *fakeMoveCrypto
	random    *seqReader
	vault     transfer.Vault
	moves     *CommitMoves
	removals  *CommitRemovals
}

func newMoveHarness() *moveHarness {
	revisions := &fakeRevisionWriter{}
	format := &fakeRevisionFormat{}
	id := &fakeIdentity{public: session.Identity{DeviceSignKey: []byte("device-sign-key")}}
	crypto := &fakeMoveCrypto{}
	random := newSeqReader()
	deps := Deps{
		Revisions: revisions,
		Metas:     syncformat.New(),
		Format:    format,
		Identity:  id,
		Crypto:    crypto,
		Random:    random,
	}
	return &moveHarness{
		revisions: revisions,
		format:    format,
		identity:  id,
		crypto:    crypto,
		random:    random,
		vault: transfer.Vault{
			ID:  []byte{0xaa, 0xbb, 0xcc, 0xdd},
			Key: [32]byte{1, 2, 3, 4, 5},
		},
		moves:    NewCommitMoves(deps),
		removals: NewCommitRemovals(deps),
	}
}

func sampleRecord(n byte, path string) transfer.FileRecord {
	fileKey := bytes.Repeat([]byte{n}, 32)
	return transfer.FileRecord{
		FileID:     []byte{0x10, n, 0x20, 0x30, 0x40, 0x50, 0x60, 0x70, 0x80, 0x90, 0xa0, 0xb0, 0xc0, 0xd0, 0xe0, 0xf0},
		Path:       path,
		BaseHash:   fmt.Sprintf("hash-%d", n),
		HeadRev:    []byte{0x20, n},
		Size:       100 + int64(n),
		ModifiedAt: 2000 + int64(n),
		Kind:       note.KindMarkdown,
		BlobID:     []byte{0x30, n},
		BlobHash:   []byte{0x40, n},
		BlobSize:   300 + uint64(n),
		SealedKey:  append([]byte("wrapped:"), fileKey...),
		Version:    uint64(n),
	}
}

func TestCommitMovesExecuteSuccessAndMetadata(t *testing.T) {
	h := newMoveHarness()
	rec := sampleRecord(3, "old/a.md")
	rec.Kind = note.KindBinary

	outcomes, err := h.moves.Execute(t.Context(), ports.MoveInput{
		Vault: h.vault,
		Moves: []transfer.Move{{Record: rec, To: "new/b.md"}},
	})
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if len(outcomes) != 1 {
		t.Fatalf("len(outcomes) = %d, want 1", len(outcomes))
	}

	got := outcomes[0]
	if got.Path != "new/b.md" {
		t.Fatalf("Path = %q, want %q", got.Path, "new/b.md")
	}
	if got.Status != transfer.Committed {
		t.Fatalf("Status = %v, want Committed", got.Status)
	}
	if !bytes.Equal(got.FileID, rec.FileID) {
		t.Fatalf("FileID = %x, want %x", got.FileID, rec.FileID)
	}
	wantRevID := []byte{0x90, 1}
	if !bytes.Equal(got.RevID, wantRevID) {
		t.Fatalf("RevID = %x, want %x", got.RevID, wantRevID)
	}
	if got.Record.Path != "new/b.md" {
		t.Fatalf("Record.Path = %q, want %q", got.Record.Path, "new/b.md")
	}
	if !bytes.Equal(got.Record.HeadRev, wantRevID) {
		t.Fatalf("Record.HeadRev = %x, want %x", got.Record.HeadRev, wantRevID)
	}
	if got.Record.Version != rec.Version+1 {
		t.Fatalf("Record.Version = %d, want %d", got.Record.Version, rec.Version+1)
	}
	if !bytes.Equal(got.Record.BlobID, rec.BlobID) || !bytes.Equal(got.Record.BlobHash, rec.BlobHash) || got.Record.BlobSize != rec.BlobSize {
		t.Fatalf("Record blob fields changed: %+v", got.Record)
	}
	if got.Record.BaseHash != rec.BaseHash || got.Record.Size != rec.Size || got.Record.ModifiedAt != rec.ModifiedAt || got.Record.Kind != rec.Kind {
		t.Fatalf("Record metadata fields changed: %+v", got.Record)
	}

	if len(h.crypto.openCalls) != 1 {
		t.Fatalf("len(openCalls) = %d, want 1", len(h.crypto.openCalls))
	}
	wantCtx := note.GetRecordKeyContext(h.vault.ID, rec.FileID)
	if !bytes.Equal(h.crypto.openCalls[0].dataContext, wantCtx) {
		t.Fatalf("OpenData context = %x, want %x", h.crypto.openCalls[0].dataContext, wantCtx)
	}
	if !bytes.Equal(h.crypto.openCalls[0].sealed, rec.SealedKey) {
		t.Fatalf("OpenData sealed = %x, want %x", h.crypto.openCalls[0].sealed, rec.SealedKey)
	}

	if len(h.revisions.calls) != 1 || len(h.revisions.calls[0].revisions) != 1 {
		t.Fatalf("unexpected commit calls: %d", len(h.revisions.calls))
	}
	if !bytes.Equal(h.revisions.calls[0].vaultID, h.vault.ID) {
		t.Fatalf("commit vaultID = %x, want %x", h.revisions.calls[0].vaultID, h.vault.ID)
	}
	rev := h.revisions.calls[0].revisions[0]
	if !bytes.Equal(rev.VaultID, h.vault.ID) || !bytes.Equal(rev.FileID, rec.FileID) || !bytes.Equal(rev.ParentID, rec.HeadRev) {
		t.Fatalf("revision ids mismatch: %+v", rev)
	}
	if !bytes.Equal(rev.BlobID, rec.BlobID) || !bytes.Equal(rev.BlobHash, rec.BlobHash) || rev.BlobSize != rec.BlobSize {
		t.Fatalf("revision blob fields mismatch: %+v", rev)
	}
	if !bytes.Equal(rev.PathHash, note.HashPath(h.vault.Key, "new/b.md")) {
		t.Fatalf("PathHash mismatch")
	}
	if rev.ShareRootID != nil || rev.IsDeleted || rev.Epoch != 0 {
		t.Fatalf("unexpected share/delete/epoch: share=%x deleted=%v epoch=%d", rev.ShareRootID, rev.IsDeleted, rev.Epoch)
	}
	if !bytes.Equal(rev.AuthorKey, []byte("device-sign-key")) {
		t.Fatalf("AuthorKey = %q, want device-sign-key", rev.AuthorKey)
	}
	if len(rev.Signature) == 0 {
		t.Fatalf("Signature is empty")
	}
	if rev.FileVersion != rec.Version+1 {
		t.Fatalf("FileVersion = %d, want %d", rev.FileVersion, rec.Version+1)
	}

	meta, err := syncformat.New().OpenVaultMeta(h.vault.Key, h.vault.ID, rec.FileID, rev.EncryptedMeta)
	if err != nil {
		t.Fatalf("OpenMeta failed: %v", err)
	}
	if meta.Path != "new/b.md" || meta.Size != rec.Size || meta.MTime != rec.ModifiedAt || meta.Hash != rec.BaseHash || meta.Kind != rec.Kind {
		t.Fatalf("opened meta mismatch: %+v", meta)
	}
	if !bytes.Equal(meta.Key, bytes.Repeat([]byte{3}, 32)) {
		t.Fatalf("opened meta key mismatch: %x", meta.Key)
	}
}

func TestCommitMovesExecuteSharedFolder(t *testing.T) {
	h := newMoveHarness()
	rec := sampleRecord(5, "a.md")
	shareID := []byte{0x77, 0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08}
	shareKey := [32]byte{9, 8, 7, 6}
	shares := []share.Root{{
		ID:     shareID,
		Folder: "team",
		Epoch:  4,
		Keys:   share.Keys{}.Add(4, shareKey),
	}}

	outcomes, err := h.moves.Execute(t.Context(), ports.MoveInput{
		Vault:  h.vault,
		Moves:  []transfer.Move{{Record: rec, To: "team/sub/doc.md"}},
		Shares: shares,
	})
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if len(outcomes) != 1 || outcomes[0].Status != transfer.Committed {
		t.Fatalf("unexpected outcomes: %+v", outcomes)
	}
	rev := h.revisions.calls[0].revisions[0]
	if !bytes.Equal(rev.ShareRootID, shareID) || rev.Epoch != 4 {
		t.Fatalf("share fields mismatch: share=%x epoch=%d", rev.ShareRootID, rev.Epoch)
	}
	meta, err := syncformat.New().OpenShareMeta(shareKey, shareID, rec.FileID, 4, rev.EncryptedMeta)
	if err != nil {
		t.Fatalf("share.OpenMeta failed: %v", err)
	}
	if meta.Path != "sub/doc.md" {
		t.Fatalf("shared meta.Path = %q, want %q", meta.Path, "sub/doc.md")
	}
}

func TestCommitMovesExecuteEmptyAndBatching(t *testing.T) {
	t.Run("empty input skips commit", func(t *testing.T) {
		h := newMoveHarness()
		outcomes, err := h.moves.Execute(t.Context(), ports.MoveInput{Vault: h.vault})
		if err != nil {
			t.Fatalf("Execute returned error: %v", err)
		}
		if len(outcomes) != 0 {
			t.Fatalf("len(outcomes) = %d, want 0", len(outcomes))
		}
		if len(h.revisions.calls) != 0 {
			t.Fatalf("len(commit calls) = %d, want 0", len(h.revisions.calls))
		}
	})

	t.Run("splits across MaxBatchRevisions", func(t *testing.T) {
		h := newMoveHarness()
		total := note.MaxBatchRevisions + 2
		moves := make([]transfer.Move, total)
		for i := range total {
			rec := sampleRecord(byte(i+1), fmt.Sprintf("old/%03d.md", i))
			moves[i] = transfer.Move{Record: rec, To: fmt.Sprintf("new/%03d.md", i)}
		}

		outcomes, err := h.moves.Execute(t.Context(), ports.MoveInput{
			Vault: h.vault,
			Moves: moves,
		})
		if err != nil {
			t.Fatalf("Execute returned error: %v", err)
		}
		if len(h.revisions.calls) != 2 {
			t.Fatalf("len(commit calls) = %d, want 2", len(h.revisions.calls))
		}
		if len(h.revisions.calls[0].revisions) != note.MaxBatchRevisions {
			t.Fatalf("first batch size = %d, want %d", len(h.revisions.calls[0].revisions), note.MaxBatchRevisions)
		}
		if len(h.revisions.calls[1].revisions) != 2 {
			t.Fatalf("second batch size = %d, want 2", len(h.revisions.calls[1].revisions))
		}
		if len(outcomes) != total {
			t.Fatalf("len(outcomes) = %d, want %d", len(outcomes), total)
		}
		for i, out := range outcomes {
			wantPath := fmt.Sprintf("new/%03d.md", i)
			if out.Path != wantPath || out.Record.Path != wantPath {
				t.Fatalf("outcome[%d] paths = (%q, %q), want %q", i, out.Path, out.Record.Path, wantPath)
			}
			if out.Status != transfer.Committed {
				t.Fatalf("outcome[%d].Status = %v, want Committed", i, out.Status)
			}
		}
	})
}

func TestCommitMovesExecuteErrors(t *testing.T) {
	t.Run("identity error", func(t *testing.T) {
		h := newMoveHarness()
		wantErr := errors.New("no identity")
		h.identity.pubErr = wantErr
		_, err := h.moves.Execute(t.Context(), ports.MoveInput{
			Vault: h.vault,
			Moves: []transfer.Move{{Record: sampleRecord(1, "a.md"), To: "b.md"}},
		})
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("open key error wraps record path", func(t *testing.T) {
		h := newMoveHarness()
		wantErr := errors.New("bad key")
		h.crypto.openFn = func(int, []byte, []byte) ([]byte, error) { return nil, wantErr }
		_, err := h.moves.Execute(t.Context(), ports.MoveInput{
			Vault: h.vault,
			Moves: []transfer.Move{{Record: sampleRecord(1, "dir/old.md"), To: "dir/new.md"}},
		})
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
		if !strings.Contains(err.Error(), "dir/old.md") {
			t.Fatalf("err = %q, want record path included", err.Error())
		}
	})

	t.Run("sealMeta error when share key missing", func(t *testing.T) {
		h := newMoveHarness()
		shares := []share.Root{{
			ID:     []byte{1, 2, 3, 4},
			Folder: "shared",
			Epoch:  2,
			Keys:   share.Keys{},
		}}
		_, err := h.moves.Execute(t.Context(), ports.MoveInput{
			Vault:  h.vault,
			Moves:  []transfer.Move{{Record: sampleRecord(1, "a.md"), To: "shared/a.md"}},
			Shares: shares,
		})
		if !errors.Is(err, errNoShareKey) {
			t.Fatalf("err = %v, want errNoShareKey", err)
		}
	})

	t.Run("sign error", func(t *testing.T) {
		h := newMoveHarness()
		wantErr := errors.New("sign failed")
		h.identity.signFn = func(int, []byte) ([]byte, error) { return nil, wantErr }
		_, err := h.moves.Execute(t.Context(), ports.MoveInput{
			Vault: h.vault,
			Moves: []transfer.Move{{Record: sampleRecord(1, "a.md"), To: "b.md"}},
		})
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("commit error", func(t *testing.T) {
		h := newMoveHarness()
		wantErr := errors.New("commit failed")
		h.revisions.commitFn = func(int, []byte, []*note.Revision) (note.CommitResult, error) {
			return note.CommitResult{}, wantErr
		}
		_, err := h.moves.Execute(t.Context(), ports.MoveInput{
			Vault: h.vault,
			Moves: []transfer.Move{{Record: sampleRecord(1, "a.md"), To: "b.md"}},
		})
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("mismatched stored revision count", func(t *testing.T) {
		h := newMoveHarness()
		h.revisions.commitFn = func(int, []byte, []*note.Revision) (note.CommitResult, error) {
			return note.CommitResult{IsCommitted: true, Revisions: nil}, nil
		}
		_, err := h.moves.Execute(t.Context(), ports.MoveInput{
			Vault: h.vault,
			Moves: []transfer.Move{{Record: sampleRecord(1, "a.md"), To: "b.md"}},
		})
		if !errors.Is(err, errUnexpectedAnswer) {
			t.Fatalf("err = %v, want errUnexpectedAnswer", err)
		}
	})
}

func TestCommitMovesExecuteConflicts(t *testing.T) {
	h := newMoveHarness()
	recA := sampleRecord(1, "a.md")
	recB := sampleRecord(2, "b.md")
	recC := sampleRecord(3, "c.md")
	headA := &note.StoredRevision{ID: []byte("head-a")}
	headB := &note.StoredRevision{ID: []byte("head-b")}
	existingB := []byte("other-file-id")

	h.revisions.commitFn = func(int, []byte, []*note.Revision) (note.CommitResult, error) {
		return note.CommitResult{
			IsCommitted: false,
			Conflicts: []note.RevisionConflict{
				{FileID: recA.FileID, Kind: note.ConflictParentMismatch, Head: headA},
				{FileID: recB.FileID, Kind: note.ConflictPathTaken, Head: headB, ExistingFileID: existingB},
			},
		}, nil
	}

	outcomes, err := h.moves.Execute(t.Context(), ports.MoveInput{
		Vault: h.vault,
		Moves: []transfer.Move{
			{Record: recA, To: "a2.md"},
			{Record: recB, To: "b2.md"},
			{Record: recC, To: "c2.md"},
		},
	})
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if len(outcomes) != 3 {
		t.Fatalf("len(outcomes) = %d, want 3", len(outcomes))
	}

	if outcomes[0].Path != "a2.md" || outcomes[0].Status != transfer.ParentMismatch || outcomes[0].Head != headA || outcomes[0].Record.Path != "" {
		t.Fatalf("outcome[0] = %+v, want ParentMismatch with headA and empty record", outcomes[0])
	}
	if outcomes[1].Path != "b2.md" || outcomes[1].Status != transfer.PathTaken || outcomes[1].Head != headB || !bytes.Equal(outcomes[1].ExistingFileID, existingB) || outcomes[1].Record.Path != "" {
		t.Fatalf("outcome[1] = %+v, want PathTaken with headB and existingB", outcomes[1])
	}
	if outcomes[2].Path != "c2.md" || outcomes[2].Status != transfer.ParentMismatch || outcomes[2].Head != nil || outcomes[2].ExistingFileID != nil || outcomes[2].Record.Path != "" {
		t.Fatalf("outcome[2] = %+v, want default ParentMismatch with nil head", outcomes[2])
	}
}

func TestCommitRemovalsExecuteSuccessAndBatching(t *testing.T) {
	t.Run("single removal sets deleted revision fields", func(t *testing.T) {
		h := newMoveHarness()
		rec := sampleRecord(7, "gone/note.md")

		outcomes, err := h.removals.Execute(t.Context(), transfer.RemoveInput{
			Vault:   h.vault,
			Records: []transfer.FileRecord{rec},
		})
		if err != nil {
			t.Fatalf("Execute returned error: %v", err)
		}
		if len(outcomes) != 1 {
			t.Fatalf("len(outcomes) = %d, want 1", len(outcomes))
		}
		got := outcomes[0]
		if got.Path != rec.Path || got.Status != transfer.Committed || !bytes.Equal(got.RevID, []byte{0x90, 1}) {
			t.Fatalf("unexpected outcome: %+v", got)
		}
		if got.Record.Path != rec.Path || !bytes.Equal(got.Record.FileID, rec.FileID) || got.Record.Version != rec.Version {
			t.Fatalf("outcome.Record = %+v, want original record", got.Record)
		}

		rev := h.revisions.calls[0].revisions[0]
		if !bytes.Equal(rev.VaultID, h.vault.ID) || !bytes.Equal(rev.FileID, rec.FileID) || !bytes.Equal(rev.ParentID, rec.HeadRev) {
			t.Fatalf("revision ids mismatch: %+v", rev)
		}
		if rev.BlobID != nil || rev.BlobHash != nil || rev.BlobSize != 0 || rev.EncryptedMeta != nil || rev.ShareRootID != nil {
			t.Fatalf("removal revision should not carry blob or metadata: %+v", rev)
		}
		if !rev.IsDeleted || rev.Epoch != 0 || rev.FileVersion != rec.Version+1 {
			t.Fatalf("unexpected flags: deleted=%v epoch=%d version=%d", rev.IsDeleted, rev.Epoch, rev.FileVersion)
		}
		if !bytes.Equal(rev.PathHash, note.HashPath(h.vault.Key, rec.Path)) {
			t.Fatalf("PathHash mismatch")
		}
		if !bytes.Equal(rev.AuthorKey, []byte("device-sign-key")) || len(rev.Signature) == 0 {
			t.Fatalf("author or signature missing: author=%q sig=%x", rev.AuthorKey, rev.Signature)
		}
	})

	t.Run("empty input skips commit", func(t *testing.T) {
		h := newMoveHarness()
		outcomes, err := h.removals.Execute(t.Context(), transfer.RemoveInput{Vault: h.vault})
		if err != nil {
			t.Fatalf("Execute returned error: %v", err)
		}
		if len(outcomes) != 0 || len(h.revisions.calls) != 0 {
			t.Fatalf("expected 0 outcomes and 0 commits, got %d and %d", len(outcomes), len(h.revisions.calls))
		}
	})

	t.Run("splits across MaxBatchRevisions", func(t *testing.T) {
		h := newMoveHarness()
		total := note.MaxBatchRevisions + 2
		records := make([]transfer.FileRecord, total)
		for i := range total {
			records[i] = sampleRecord(byte(i+1), fmt.Sprintf("del/%03d.md", i))
		}
		outcomes, err := h.removals.Execute(t.Context(), transfer.RemoveInput{
			Vault:   h.vault,
			Records: records,
		})
		if err != nil {
			t.Fatalf("Execute returned error: %v", err)
		}
		if len(h.revisions.calls) != 2 {
			t.Fatalf("len(commit calls) = %d, want 2", len(h.revisions.calls))
		}
		if len(h.revisions.calls[0].revisions) != note.MaxBatchRevisions || len(h.revisions.calls[1].revisions) != 2 {
			t.Fatalf("batch sizes = (%d, %d)", len(h.revisions.calls[0].revisions), len(h.revisions.calls[1].revisions))
		}
		if len(outcomes) != total {
			t.Fatalf("len(outcomes) = %d, want %d", len(outcomes), total)
		}
		for i, out := range outcomes {
			wantPath := fmt.Sprintf("del/%03d.md", i)
			if out.Path != wantPath || out.Record.Path != wantPath {
				t.Fatalf("outcome[%d] paths = (%q, %q), want %q", i, out.Path, out.Record.Path, wantPath)
			}
		}
	})
}

func TestCommitRemovalsExecuteErrorsAndConflicts(t *testing.T) {
	t.Run("identity error", func(t *testing.T) {
		h := newMoveHarness()
		wantErr := errors.New("no identity")
		h.identity.pubErr = wantErr
		_, err := h.removals.Execute(t.Context(), transfer.RemoveInput{
			Vault:   h.vault,
			Records: []transfer.FileRecord{sampleRecord(1, "a.md")},
		})
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("sign error", func(t *testing.T) {
		h := newMoveHarness()
		wantErr := errors.New("sign failed")
		h.identity.signFn = func(int, []byte) ([]byte, error) { return nil, wantErr }
		_, err := h.removals.Execute(t.Context(), transfer.RemoveInput{
			Vault:   h.vault,
			Records: []transfer.FileRecord{sampleRecord(1, "a.md")},
		})
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("commit error", func(t *testing.T) {
		h := newMoveHarness()
		wantErr := errors.New("commit failed")
		h.revisions.commitFn = func(int, []byte, []*note.Revision) (note.CommitResult, error) {
			return note.CommitResult{}, wantErr
		}
		_, err := h.removals.Execute(t.Context(), transfer.RemoveInput{
			Vault:   h.vault,
			Records: []transfer.FileRecord{sampleRecord(1, "a.md")},
		})
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("mismatched stored revision count", func(t *testing.T) {
		h := newMoveHarness()
		h.revisions.commitFn = func(int, []byte, []*note.Revision) (note.CommitResult, error) {
			return note.CommitResult{IsCommitted: true, Revisions: nil}, nil
		}
		_, err := h.removals.Execute(t.Context(), transfer.RemoveInput{
			Vault:   h.vault,
			Records: []transfer.FileRecord{sampleRecord(1, "a.md")},
		})
		if !errors.Is(err, errUnexpectedAnswer) {
			t.Fatalf("err = %v, want errUnexpectedAnswer", err)
		}
	})

	t.Run("conflict preserves path and record", func(t *testing.T) {
		h := newMoveHarness()
		rec := sampleRecord(4, "old.md")
		head := &note.StoredRevision{ID: []byte("remote-head")}
		h.revisions.commitFn = func(int, []byte, []*note.Revision) (note.CommitResult, error) {
			return note.CommitResult{
				IsCommitted: false,
				Conflicts:   []note.RevisionConflict{{FileID: rec.FileID, Kind: note.ConflictParentMismatch, Head: head}},
			}, nil
		}
		outcomes, err := h.removals.Execute(t.Context(), transfer.RemoveInput{
			Vault:   h.vault,
			Records: []transfer.FileRecord{rec},
		})
		if err != nil {
			t.Fatalf("Execute returned error: %v", err)
		}
		if len(outcomes) != 1 || outcomes[0].Status != transfer.ParentMismatch || outcomes[0].Head != head {
			t.Fatalf("unexpected outcome: %+v", outcomes)
		}
		if outcomes[0].Path != rec.Path || outcomes[0].Record.Path != rec.Path {
			t.Fatalf("outcome path/record mismatch: %+v", outcomes[0])
		}
	})
}

func TestCommitMoves_SealsAFileMovedOutOfASharedFolderForTheVaultOnly(t *testing.T) {
	h := newMoveHarness()
	rec := sampleRecord(5, "team/doc.md")

	_, err := h.moves.Execute(t.Context(), ports.MoveInput{
		Vault: h.vault,
		Moves: []transfer.Move{{Record: rec, To: "Plans/doc.md"}},
		Shares: []share.Root{{
			ID: bytes.Repeat([]byte{0x77}, 16), Folder: "team", Epoch: 4, Keys: share.Keys{}.Add(4, [32]byte{9}),
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	rev := h.revisions.calls[0].revisions[0]
	if rev.ShareRootID != nil || rev.Epoch != 0 {
		t.Errorf("share fields = (%x, %d), want none", rev.ShareRootID, rev.Epoch)
	}
	meta, err := syncformat.New().OpenVaultMeta(h.vault.Key, h.vault.ID, rec.FileID, rev.EncryptedMeta)
	if err != nil || meta.Path != "Plans/doc.md" {
		t.Errorf("meta = (%+v, %v), want Plans/doc.md under the key of the vault", meta, err)
	}
}
