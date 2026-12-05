package share

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/syncformat"
)

func TestRewrapFolder_PaginationFilteringBatchingConflictsAndErrors(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("boom")
	shareID := []byte{5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5}
	var shareKey [32]byte
	shareKey[0] = 0x7a

	makeRoot := func(remote []byte, folder string) domainshare.Root {
		return domainshare.Root{
			ID:      shareID,
			VaultID: remote,
			Folder:  folder,
			Epoch:   0,
			Keys:    domainshare.Keys{}.Add(0, shareKey),
			Version: 1,
		}
	}

	t.Run("paginates heads, skips ineligible revisions, opens epoch 1 key, and seals relative path", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		// Eligible file sealed under epoch 1 vault key.
		fileOK := []byte{10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}
		revOK := env.makeStoredRevision(t, fileOK, "Docs/sub/note.md", 3, 1, env.vaultKey1)

		// Ineligible revisions: nil head, nil Revision, deleted, already shared, unverified, missing epoch key, bad meta, outside folder.
		revDeleted := env.makeStoredRevision(t, []byte{10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2}, "Docs/del.md", 1, 0, env.vaultKey0)
		revDeleted.Revision.IsDeleted = true

		revShared := env.makeStoredRevision(t, []byte{10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 3}, "Docs/shared.md", 1, 0, env.vaultKey0)
		revShared.Revision.ShareRootID = shareID
		revShared.Revision.Signature = computeTestSig(env.acc.deviceKey, env.revFmt.GetRevisionMessage(revShared.Revision))
		sharedRevID := env.revFmt.GetRevisionID(revShared.Revision)
		revShared.ID = sharedRevID[:]

		revBadSig := env.makeStoredRevision(t, []byte{10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 4}, "Docs/badsig.md", 1, 0, env.vaultKey0)
		revBadSig.Revision.Signature = make([]byte, 64)

		revUnknownEpoch := env.makeStoredRevision(t, []byte{10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 5}, "Docs/epoch9.md", 1, 9, env.vaultKey0)

		revBadMeta := env.makeStoredRevision(t, []byte{10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 6}, "Docs/badmeta.md", 1, 0, env.vaultKey0)
		revBadMeta.Revision.EncryptedMeta = []byte("corrupt")
		revBadMeta.Revision.Signature = computeTestSig(env.acc.deviceKey, env.revFmt.GetRevisionMessage(revBadMeta.Revision))
		badMetaID := env.revFmt.GetRevisionID(revBadMeta.Revision)
		revBadMeta.ID = badMetaID[:]

		revOutside := env.makeStoredRevision(t, []byte{10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 7}, "Elsewhere/note.md", 1, 0, env.vaultKey0)

		env.revs.pages = []note.RevisionPage{
			{Changes: []*note.StoredRevision{nil, {Revision: nil}, revDeleted, revShared, revBadSig}, NextSeq: 5, HasMore: true},
			{Changes: []*note.StoredRevision{revUnknownEpoch, revBadMeta, revOutside, revOK}, NextSeq: 9, HasMore: false},
		}

		if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, makeRoot(env.remote, "Docs")); err != nil {
			t.Fatalf("RewrapFolder err = %v", err)
		}
		if !slices.Equal(env.revs.pageSinces, []uint64{0, 5}) {
			t.Errorf("pageSinces = %v, want [0 5]", env.revs.pageSinces)
		}
		if len(env.revs.batches) != 1 || len(env.revs.batches[0]) != 1 {
			t.Fatalf("batches = %+v, want 1 batch of 1", env.revs.batches)
		}
		got := env.revs.batches[0][0]
		if !bytes.Equal(got.FileID, fileOK) || got.FileVersion != 4 || !bytes.Equal(got.ParentID, revOK.ID) || !bytes.Equal(got.ShareRootID, shareID) {
			t.Errorf("got revision = %+v", got)
		}
		opened, err := syncformat.New().OpenShareMeta(shareKey, shareID, fileOK, 0, got.EncryptedMeta)
		if err != nil || opened.Path != "sub/note.md" {
			t.Errorf("opened share meta = (%+v, %v), want Path=sub/note.md", opened, err)
		}
	})

	t.Run("splits more than rewrapBatch revisions into multiple commits", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		changes := make([]*note.StoredRevision, rewrapBatch+5)
		for i := range changes {
			fid := []byte{20, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, byte(i >> 8), byte(i)}
			changes[i] = env.makeStoredRevision(t, fid, fmt.Sprintf("Docs/f-%d.md", i), 1, 0, env.vaultKey0)
		}
		env.revs.pages = []note.RevisionPage{{Changes: changes, HasMore: false}}

		if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, makeRoot(env.remote, "Docs")); err != nil {
			t.Fatalf("RewrapFolder err = %v", err)
		}
		if len(env.revs.batches) != 2 || len(env.revs.batches[0]) != rewrapBatch || len(env.revs.batches[1]) != 5 {
			t.Fatalf("batch sizes = [%d, %d], want [%d, 5]", len(env.revs.batches[0]), len(env.revs.batches[1]), rewrapBatch)
		}
	})

	t.Run("resolves ParentMismatch conflicts by rebuilding, dropping deleted heads, and retrying", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		fKeep := []byte{30, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}
		fRebuild := []byte{30, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2}
		fDrop := []byte{30, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 3}

		revKeep := env.makeStoredRevision(t, fKeep, "Docs/keep.md", 1, 0, env.vaultKey0)
		revRebuildV1 := env.makeStoredRevision(t, fRebuild, "Docs/edit.md", 1, 0, env.vaultKey0)
		revRebuildV2 := env.makeStoredRevision(t, fRebuild, "Docs/edit.md", 2, 0, env.vaultKey0)
		revDropV1 := env.makeStoredRevision(t, fDrop, "Docs/gone.md", 1, 0, env.vaultKey0)
		revDropV2 := env.makeStoredRevision(t, fDrop, "Docs/gone.md", 2, 0, env.vaultKey0)
		revDropV2.Revision.IsDeleted = true

		env.revs.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{revKeep, revRebuildV1, revDropV1}}}
		env.revs.commitFn = func(call int, batch []*note.Revision) (note.CommitResult, error) {
			if call == 1 {
				return note.CommitResult{
					IsCommitted: false,
					Conflicts: []note.RevisionConflict{
						{FileID: fRebuild, Kind: note.ConflictParentMismatch, Head: revRebuildV2},
						{FileID: fDrop, Kind: note.ConflictParentMismatch, Head: revDropV2},
					},
				}, nil
			}
			if len(batch) != 2 {
				t.Errorf("retry batch len = %d, want 2", len(batch))
			}
			return note.CommitResult{IsCommitted: true}, nil
		}

		if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, makeRoot(env.remote, "Docs")); err != nil {
			t.Fatalf("RewrapFolder conflict retry err = %v", err)
		}
		if env.revs.commitCalls != 2 {
			t.Fatalf("commitCalls = %d, want 2", env.revs.commitCalls)
		}
		rebuilt := env.revs.batches[1][1]
		if !bytes.Equal(rebuilt.FileID, fRebuild) || rebuilt.FileVersion != 3 || !bytes.Equal(rebuilt.ParentID, revRebuildV2.ID) {
			t.Errorf("rebuilt = %+v, want FileVersion=3 ParentID=v2", rebuilt)
		}
	})

	t.Run("stops without retry when all conflicting files drop out", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		fDrop := []byte{31, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}
		revV1 := env.makeStoredRevision(t, fDrop, "Docs/gone.md", 1, 0, env.vaultKey0)
		revV2 := env.makeStoredRevision(t, fDrop, "Docs/gone.md", 2, 0, env.vaultKey0)
		revV2.Revision.IsDeleted = true
		env.revs.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{revV1}}}
		env.revs.commitFn = func(_ int, _ []*note.Revision) (note.CommitResult, error) {
			return note.CommitResult{
				IsCommitted: false,
				Conflicts:   []note.RevisionConflict{{FileID: fDrop, Kind: note.ConflictParentMismatch, Head: revV2}},
			}, nil
		}

		if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, makeRoot(env.remote, "Docs")); err != nil {
			t.Fatalf("err = %v, want nil", err)
		}
		if env.revs.commitCalls != 1 {
			t.Fatalf("commitCalls = %d, want 1", env.revs.commitCalls)
		}
	})

	t.Run("returns ErrLogBusy after rewrapTries conflicts and an error for a non-parent conflict", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		fid := []byte{32, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}
		rev := env.makeStoredRevision(t, fid, "Docs/a.md", 1, 0, env.vaultKey0)
		env.revs.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{rev}}}

		env.revs.commitFn = func(_ int, _ []*note.Revision) (note.CommitResult, error) {
			return note.CommitResult{
				IsCommitted: false,
				Conflicts:   []note.RevisionConflict{{FileID: fid, Kind: note.ConflictParentMismatch, Head: rev}},
			}, nil
		}
		if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, makeRoot(env.remote, "Docs")); !errors.Is(err, domainshare.ErrLogBusy) {
			t.Fatalf("busy err = %v, want ErrLogBusy", err)
		}
		if env.revs.commitCalls != rewrapTries {
			t.Fatalf("commitCalls = %d, want %d", env.revs.commitCalls, rewrapTries)
		}

		env.revs.pageCalls = 0
		env.revs.commitCalls = 0
		env.revs.commitFn = func(_ int, _ []*note.Revision) (note.CommitResult, error) {
			return note.CommitResult{
				IsCommitted: false,
				Conflicts:   []note.RevisionConflict{{FileID: fid, Kind: note.ConflictPathTaken}},
			}, nil
		}
		if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, makeRoot(env.remote, "Docs")); err == nil || errors.Is(err, domainshare.ErrLogBusy) {
			t.Fatalf("unknown conflict err = %v, want the error of a conflict with no answer", err)
		}
	})

	t.Run("propagates open, readHeads, build, commit, resolve, and setPhase errors", func(t *testing.T) {
		t.Parallel()
		t.Run("open ReadLink, bad hex, OpenKeys, getAuthors, second Identity, missing share key", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			root := makeRoot(env.remote, "Docs")

			env.links.readErr = sentinel
			if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, root); !errors.Is(err, sentinel) {
				t.Fatalf("ReadLink err = %v", err)
			}
			env.links.readErr = nil

			env.links.link.RemoteVaultID = "zz-bad-hex"
			if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, root); err == nil {
				t.Fatalf("expected bad hex error")
			}
			env.links.link.RemoteVaultID = hex.EncodeToString(env.remote)

			env.crypto.openErr = sentinel
			if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, root); !errors.Is(err, sentinel) {
				t.Fatalf("OpenKeys err = %v", err)
			}
			env.crypto.openErr = nil

			env.chain.err = sentinel
			if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, root); !errors.Is(err, sentinel) {
				t.Fatalf("getAuthors err = %v", err)
			}
			env.chain.err = nil

			env.id.idCalls = 0
			env.id.idErr = sentinel
			env.id.idErrAt = 2
			if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, root); !errors.Is(err, sentinel) {
				t.Fatalf("second GetPublicIdentity err = %v", err)
			}
			env.id.idErr = nil
			env.id.idErrAt = 0

			rootNoKey := makeRoot(env.remote, "Docs")
			rootNoKey.Epoch = 5
			if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, rootNoKey); !errors.Is(err, domainshare.ErrNoKey) {
				t.Fatalf("missing key err = %v, want ErrNoKey", err)
			}
		})

		t.Run("readHeads GetPage and CheckPage errors", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			env.revs.getPageErr = sentinel
			if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, makeRoot(env.remote, "Docs")); !errors.Is(err, sentinel) {
				t.Fatalf("GetPage err = %v", err)
			}

			env.revs.getPageErr = nil
			env.revs.pageCalls = 0
			env.revs.pages = []note.RevisionPage{{NextSeq: 0, HasMore: true}}
			env.revFmt.checkPageFn = func(_ int, _, _ uint64, _ bool) error { return note.ErrPageStuck }
			if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, makeRoot(env.remote, "Docs")); !errors.Is(err, note.ErrPageStuck) {
				t.Fatalf("CheckPage err = %v, want ErrPageStuck", err)
			}
		})

		t.Run("build SealMeta random error, SignAsDevice error, Commit error, resolve build error", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			fid := []byte{33, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}
			rev := env.makeStoredRevision(t, fid, "Docs/a.md", 1, 0, env.vaultKey0)
			env.revs.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{rev}}}

			env.deps.Read.Random = &limitRandom{remaining: 0, err: sentinel}
			if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, makeRoot(env.remote, "Docs")); !errors.Is(err, sentinel) {
				t.Fatalf("SealMeta random err = %v", err)
			}
			env.deps.Read.Random = rand.Reader

			env.revs.pageCalls = 0
			env.id.signErr = sentinel
			if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, makeRoot(env.remote, "Docs")); !errors.Is(err, sentinel) {
				t.Fatalf("SignAsDevice err = %v", err)
			}
			env.id.signErr = nil

			env.revs.pageCalls = 0
			env.revs.commitFn = func(_ int, _ []*note.Revision) (note.CommitResult, error) {
				return note.CommitResult{}, sentinel
			}
			if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, makeRoot(env.remote, "Docs")); !errors.Is(err, sentinel) {
				t.Fatalf("Commit err = %v", err)
			}

			// Error during resolve -> r.build(at.Head) fails on Random.
			env.revs.pageCalls = 0
			env.deps.Read.Random = &limitRandom{remaining: 24, err: sentinel}
			env.revs.commitFn = func(_ int, _ []*note.Revision) (note.CommitResult, error) {
				return note.CommitResult{
					IsCommitted: false,
					Conflicts:   []note.RevisionConflict{{FileID: fid, Kind: note.ConflictParentMismatch, Head: rev}},
				}, nil
			}
			if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, makeRoot(env.remote, "Docs")); !errors.Is(err, sentinel) {
				t.Fatalf("resolve build err = %v, want %v", err, sentinel)
			}
		})
	})
}

type stubHealth struct{ items map[string]health.Item }

func (s *stubHealth) Report(_ context.Context, item health.Item) error {
	s.items[item.Key] = item
	return nil
}

func (s *stubHealth) Clear(_ context.Context, key string) error {
	delete(s.items, key)
	return nil
}
