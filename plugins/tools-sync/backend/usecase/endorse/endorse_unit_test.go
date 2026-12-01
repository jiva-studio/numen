package endorse

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

func computeTestSig(key, message []byte) []byte {
	first := sha256.Sum256(slices.Concat(key, message))
	second := sha256.Sum256(slices.Concat(message, key))
	return slices.Concat(first[:], second[:])
}

type stubIdentity struct {
	id        session.Identity
	idErr     error
	idCalls   int
	signErr   error
	signErrAt int
	signCalls int
}

func (s *stubIdentity) GetPublicIdentity(_ context.Context) (session.Identity, error) {
	s.idCalls++
	if s.idErr != nil {
		return session.Identity{}, s.idErr
	}
	return s.id, nil
}

func (s *stubIdentity) SignAsDevice(_ context.Context, message []byte) ([]byte, error) {
	s.signCalls++
	if s.signErr != nil && (s.signErrAt == 0 || s.signCalls == s.signErrAt) {
		return nil, s.signErr
	}
	return computeTestSig(s.id.DeviceSignKey, message), nil
}

type stubHost struct {
	vaults    []domain.Vault
	vaultsErr error
	calls     int
}

func (s *stubHost) GetVaults(_ context.Context) ([]domain.Vault, error) {
	s.calls++
	if s.vaultsErr != nil {
		return nil, s.vaultsErr
	}
	return slices.Clone(s.vaults), nil
}

func (s *stubHost) GetFiles(_ domain.VaultID) ports.Files         { return nil }
func (s *stubHost) GetAbsent(_ domain.VaultID) ports.Absent       { return nil }
func (s *stubHost) GetTransfers(_ domain.VaultID) ports.Transfers { return nil }
func (s *stubHost) Store(_ domain.VaultID) ports.Store            { return nil }

type stubLinks struct {
	links   map[domain.VaultID]vaultlink.Link
	readErr map[domain.VaultID]error
}

func (s *stubLinks) ReadLink(_ context.Context, id domain.VaultID) (vaultlink.Link, error) {
	if err, ok := s.readErr[id]; ok {
		return vaultlink.Link{}, err
	}
	link, ok := s.links[id]
	if !ok {
		return vaultlink.Link{}, vaultlink.ErrNotConnected
	}
	return link, nil
}

func (s *stubLinks) WriteLink(_ context.Context, _ domain.VaultID, _ vaultlink.Link) error {
	return nil
}

func (s *stubLinks) UpdateLink(_ context.Context, _ domain.VaultID, _ func(*vaultlink.Link) error) error {
	return nil
}

type pageCall struct {
	vaultID []byte
	since   uint64
	limit   uint32
}

type commitCall struct {
	vaultID   []byte
	revisions []*note.Revision
}

type stubRevisions struct {
	getPageFn   func(call int, vaultID []byte, since uint64, limit uint32) (note.RevisionPage, error)
	commitFn    func(call int, vaultID []byte, revisions []*note.Revision) (note.CommitResult, error)
	pageCalls   []pageCall
	commitCalls []commitCall
}

func (s *stubRevisions) GetPage(_ context.Context, vaultID []byte, since uint64, limit uint32) (note.RevisionPage, error) {
	s.pageCalls = append(s.pageCalls, pageCall{vaultID: bytes.Clone(vaultID), since: since, limit: limit})
	if s.getPageFn != nil {
		return s.getPageFn(len(s.pageCalls), vaultID, since, limit)
	}
	return note.RevisionPage{}, nil
}

func (s *stubRevisions) Commit(_ context.Context, vaultID []byte, revisions []*note.Revision) (note.CommitResult, error) {
	s.commitCalls = append(s.commitCalls, commitCall{vaultID: bytes.Clone(vaultID), revisions: slices.Clone(revisions)})
	if s.commitFn != nil {
		return s.commitFn(len(s.commitCalls), vaultID, revisions)
	}
	return note.CommitResult{IsCommitted: true}, nil
}

type checkPageCall struct {
	pages   int
	since   uint64
	next    uint64
	hasMore bool
}

type stubFormat struct {
	checkRevErr    error
	checkPageFn    func(pages int, since, next uint64, hasMore bool) error
	checkPageCalls []checkPageCall
}

func (f *stubFormat) CheckRevision(_ *note.Revision) error { return f.checkRevErr }

func (f *stubFormat) GetRevisionID(rev *note.Revision) [32]byte {
	return sha256.Sum256(fmt.Appendf(nil, "%x:%x:%d:%x:%t", rev.VaultID, rev.FileID, rev.FileVersion, rev.ParentID, rev.IsDeleted))
}

func (f *stubFormat) GetRevisionMessage(rev *note.Revision) []byte {
	return fmt.Appendf(nil, "msg:%x:%x:%d:%x:%x:%x:%d:%x:%x:%x:%t:%d:%x",
		rev.VaultID, rev.FileID, rev.FileVersion, rev.ParentID, rev.BlobID, rev.BlobHash,
		rev.BlobSize, rev.EncryptedMeta, rev.PathHash, rev.ShareRootID, rev.IsDeleted, rev.Epoch, rev.AuthorKey)
}

func (f *stubFormat) CheckPage(pages int, since, next uint64, hasMore bool) error {
	f.checkPageCalls = append(f.checkPageCalls, checkPageCall{pages: pages, since: since, next: next, hasMore: hasMore})
	if f.checkPageFn != nil {
		return f.checkPageFn(pages, since, next, hasMore)
	}
	return nil
}

func (f *stubFormat) VerifySignature(key, signature, message []byte) bool {
	return bytes.Equal(signature, computeTestSig(key, message))
}

type endorseEnv struct {
	ownKey     []byte
	revokedKey []byte
	otherKey   []byte
	remote     []byte
	id         *stubIdentity
	host       *stubHost
	links      *stubLinks
	revs       *stubRevisions
	format     *stubFormat
	deps       Deps
}

func newEndorseEnv() *endorseEnv {
	ownKey := bytes.Repeat([]byte{0x11}, 32)
	revokedKey := bytes.Repeat([]byte{0x22}, 32)
	otherKey := bytes.Repeat([]byte{0x33}, 32)
	remote := []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10}

	id := &stubIdentity{id: session.Identity{DeviceSignKey: ownKey}}
	host := &stubHost{vaults: []domain.Vault{{ID: "vault-1", Name: "Primary"}}}
	links := &stubLinks{
		links: map[domain.VaultID]vaultlink.Link{
			"vault-1": {RemoteVaultID: hex.EncodeToString(remote), Kind: vaultlink.KindOwn},
		},
		readErr: map[domain.VaultID]error{},
	}
	revs := &stubRevisions{}
	format := &stubFormat{}
	deps := Deps{Identity: id, Host: host, State: links, Revisions: revs, Format: format}

	return &endorseEnv{
		ownKey: ownKey, revokedKey: revokedKey, otherKey: otherKey, remote: remote,
		id: id, host: host, links: links, revs: revs, format: format, deps: deps,
	}
}

func (e *endorseEnv) buildStoredRevision(vaultID, fileID, authorKey []byte, version uint64, isDeleted bool) *note.StoredRevision {
	rev := &note.Revision{
		VaultID:       vaultID,
		FileID:        fileID,
		ParentID:      []byte("parent-" + string(fileID)),
		BlobID:        []byte("blob-" + string(fileID)),
		BlobHash:      []byte("hash-" + string(fileID)),
		BlobSize:      128 + version,
		EncryptedMeta: []byte("meta-" + string(fileID)),
		PathHash:      []byte("path-" + string(fileID)),
		ShareRootID:   []byte("share-" + string(fileID)),
		IsDeleted:     isDeleted,
		Epoch:         3,
		AuthorKey:     authorKey,
		FileVersion:   version,
	}
	rev.Signature = computeTestSig(authorKey, e.format.GetRevisionMessage(rev))
	id := e.format.GetRevisionID(rev)
	return &note.StoredRevision{Revision: rev, ID: id[:], Seq: version}
}

func TestEndorse_ExecuteEarlyExitsAndVaultFiltering(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("port failure")

	t.Run("empty revoked list returns nil without calling ports", func(t *testing.T) {
		t.Parallel()
		env := newEndorseEnv()
		if err := NewEndorse(env.deps).Execute(t.Context(), nil); err != nil {
			t.Fatalf("Execute(nil) = %v, want nil", err)
		}
		if env.id.idCalls != 0 || env.host.calls != 0 {
			t.Fatalf("port calls = (id:%d, host:%d), want (0, 0)", env.id.idCalls, env.host.calls)
		}
	})

	t.Run("propagates identity and host errors", func(t *testing.T) {
		t.Parallel()
		env := newEndorseEnv()
		env.id.idErr = sentinel
		if err := NewEndorse(env.deps).Execute(t.Context(), [][]byte{env.revokedKey}); !errors.Is(err, sentinel) {
			t.Fatalf("identity err = %v, want %v", err, sentinel)
		}
		if env.host.calls != 0 {
			t.Fatalf("host calls = %d, want 0", env.host.calls)
		}

		env.id.idErr = nil
		env.host.vaultsErr = sentinel
		if err := NewEndorse(env.deps).Execute(t.Context(), [][]byte{env.revokedKey}); !errors.Is(err, sentinel) {
			t.Fatalf("host err = %v, want %v", err, sentinel)
		}
	})

	t.Run("skips unconnected and received vaults, propagates read and hex errors, endorses own vaults", func(t *testing.T) {
		t.Parallel()
		env := newEndorseEnv()
		remote2 := bytes.Repeat([]byte{0xaa}, 16)
		env.host.vaults = []domain.Vault{
			{ID: "unconnected", Name: "Local"},
			{ID: "received", Name: "Shared"},
			{ID: "vault-1", Name: "Own 1"},
			{ID: "vault-2", Name: "Own 2"},
		}
		env.links.links["received"] = vaultlink.Link{RemoteVaultID: hex.EncodeToString(remote2), Kind: vaultlink.KindReceived}
		env.links.links["vault-2"] = vaultlink.Link{RemoteVaultID: hex.EncodeToString(remote2), Kind: vaultlink.KindOwn}

		head1 := env.buildStoredRevision(env.remote, []byte("file-1"), env.revokedKey, 2, false)
		head2 := env.buildStoredRevision(remote2, []byte("file-2"), env.revokedKey, 4, true)
		endorsed := map[string]bool{}
		env.revs.getPageFn = func(_ int, vaultID []byte, _ uint64, _ uint32) (note.RevisionPage, error) {
			key := hex.EncodeToString(vaultID)
			if endorsed[key] {
				return note.RevisionPage{}, nil
			}
			if bytes.Equal(vaultID, env.remote) {
				return note.RevisionPage{Changes: []*note.StoredRevision{head1}, NextSeq: 1}, nil
			}
			if bytes.Equal(vaultID, remote2) {
				return note.RevisionPage{Changes: []*note.StoredRevision{head2}, NextSeq: 1}, nil
			}
			return note.RevisionPage{}, nil
		}
		env.revs.commitFn = func(_ int, vaultID []byte, _ []*note.Revision) (note.CommitResult, error) {
			endorsed[hex.EncodeToString(vaultID)] = true
			return note.CommitResult{IsCommitted: true}, nil
		}

		if err := NewEndorse(env.deps).Execute(t.Context(), [][]byte{env.revokedKey}); err != nil {
			t.Fatalf("Execute = %v, want nil", err)
		}
		if len(env.revs.commitCalls) != 2 {
			t.Fatalf("commit calls = %d, want 2", len(env.revs.commitCalls))
		}
		if !bytes.Equal(env.revs.commitCalls[0].vaultID, env.remote) || !bytes.Equal(env.revs.commitCalls[1].vaultID, remote2) {
			t.Fatalf("committed vaults = (%x, %x), want (%x, %x)", env.revs.commitCalls[0].vaultID, env.revs.commitCalls[1].vaultID, env.remote, remote2)
		}
	})

	t.Run("ReadLink error, bad remote hex, and wrapped confirmVault error", func(t *testing.T) {
		t.Parallel()
		env := newEndorseEnv()
		env.links.readErr["vault-1"] = sentinel
		if err := NewEndorse(env.deps).Execute(t.Context(), [][]byte{env.revokedKey}); !errors.Is(err, sentinel) {
			t.Fatalf("ReadLink err = %v, want %v", err, sentinel)
		}

		delete(env.links.readErr, "vault-1")
		env.links.links["vault-1"] = vaultlink.Link{RemoteVaultID: "not-hex!", Kind: vaultlink.KindOwn}
		if err := NewEndorse(env.deps).Execute(t.Context(), [][]byte{env.revokedKey}); err == nil {
			t.Fatal("expected hex decode error")
		}

		env.links.links["vault-1"] = vaultlink.Link{RemoteVaultID: hex.EncodeToString(env.remote), Kind: vaultlink.KindOwn}
		env.revs.getPageFn = func(_ int, _ []byte, _ uint64, _ uint32) (note.RevisionPage, error) {
			return note.RevisionPage{}, sentinel
		}
		err := NewEndorse(env.deps).Execute(t.Context(), [][]byte{env.revokedKey})
		if !errors.Is(err, sentinel) || !strings.Contains(err.Error(), "vault-1") {
			t.Fatalf("confirmVault err = %v, want wrapped %v naming vault-1", err, sentinel)
		}
	})
}

func TestEndorse_ListHeadsPaginationAndVerification(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("page error")

	t.Run("paginates, filters by revoked keys and valid verification, checks page progress", func(t *testing.T) {
		t.Parallel()
		env := newEndorseEnv()
		revoked2 := bytes.Repeat([]byte{0x44}, 32)
		valid1 := env.buildStoredRevision(env.remote, []byte("f1"), env.revokedKey, 1, false)
		valid2 := env.buildStoredRevision(env.remote, []byte("f2"), revoked2, 2, true)
		otherAuthor := env.buildStoredRevision(env.remote, []byte("f3"), env.otherKey, 1, false)
		wrongVault := env.buildStoredRevision(bytes.Repeat([]byte{0xff}, 16), []byte("f4"), env.revokedKey, 1, false)
		badSig := env.buildStoredRevision(env.remote, []byte("f5"), env.revokedKey, 1, false)
		badSig.Revision.Signature = bytes.Repeat([]byte{0x00}, 64)

		env.revs.getPageFn = func(call int, _ []byte, _ uint64, _ uint32) (note.RevisionPage, error) {
			if call == 1 {
				return note.RevisionPage{
					Changes: []*note.StoredRevision{valid1, otherAuthor, nil, wrongVault},
					NextSeq: 10,
					HasMore: true,
				}, nil
			}
			return note.RevisionPage{
				Changes: []*note.StoredRevision{badSig, valid2},
				NextSeq: 25,
				HasMore: false,
			}, nil
		}

		heads, err := NewEndorse(env.deps).listHeads(t.Context(), env.remote, [][]byte{env.revokedKey, revoked2})
		if err != nil {
			t.Fatalf("listHeads = %v, want nil", err)
		}
		if len(heads) != 2 || !bytes.Equal(heads[0].Revision.FileID, []byte("f1")) || !bytes.Equal(heads[1].Revision.FileID, []byte("f2")) {
			t.Fatalf("heads = %+v, want [f1, f2]", heads)
		}
		if len(env.revs.pageCalls) != 2 || env.revs.pageCalls[0].since != 0 || env.revs.pageCalls[0].limit != 0 ||
			env.revs.pageCalls[1].since != 10 || env.revs.pageCalls[1].limit != 0 {
			t.Fatalf("pageCalls = %+v, want since 0 then 10 with limit 0", env.revs.pageCalls)
		}
		if len(env.format.checkPageCalls) != 2 ||
			env.format.checkPageCalls[0] != (checkPageCall{pages: 1, since: 0, next: 10, hasMore: true}) ||
			env.format.checkPageCalls[1] != (checkPageCall{pages: 2, since: 10, next: 25, hasMore: false}) {
			t.Fatalf("checkPageCalls = %+v", env.format.checkPageCalls)
		}
	})

	t.Run("propagates GetPage and CheckPage errors", func(t *testing.T) {
		t.Parallel()
		env := newEndorseEnv()
		env.revs.getPageFn = func(_ int, _ []byte, _ uint64, _ uint32) (note.RevisionPage, error) {
			return note.RevisionPage{}, sentinel
		}
		if _, err := NewEndorse(env.deps).listHeads(t.Context(), env.remote, [][]byte{env.revokedKey}); !errors.Is(err, sentinel) {
			t.Fatalf("GetPage err = %v, want %v", err, sentinel)
		}

		env.revs.getPageFn = func(_ int, _ []byte, _ uint64, _ uint32) (note.RevisionPage, error) {
			return note.RevisionPage{NextSeq: 5, HasMore: true}, nil
		}
		env.format.checkPageFn = func(_ int, _, _ uint64, _ bool) error { return sentinel }
		if _, err := NewEndorse(env.deps).listHeads(t.Context(), env.remote, [][]byte{env.revokedKey}); !errors.Is(err, sentinel) {
			t.Fatalf("CheckPage err = %v, want %v", err, sentinel)
		}
	})
}

func TestEndorse_SignAndCommitFieldsAndConflicts(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("commit failure")

	t.Run("copies all revision fields, increments version, sets parent and own signature", func(t *testing.T) {
		t.Parallel()
		env := newEndorseEnv()
		headLive := env.buildStoredRevision(env.remote, []byte("live"), env.revokedKey, 7, false)
		headDel := env.buildStoredRevision(env.remote, []byte("del"), env.revokedKey, 3, true)

		if err := NewEndorse(env.deps).commit(t.Context(), env.remote, env.ownKey, []*note.StoredRevision{headLive, headDel}); err != nil {
			t.Fatalf("commit = %v, want nil", err)
		}
		if len(env.revs.commitCalls) != 1 || len(env.revs.commitCalls[0].revisions) != 2 {
			t.Fatalf("commitCalls = %+v, want 1 call with 2 revisions", env.revs.commitCalls)
		}

		for idx, pair := range []struct {
			src *note.StoredRevision
			got *note.Revision
		}{
			{headLive, env.revs.commitCalls[0].revisions[0]},
			{headDel, env.revs.commitCalls[0].revisions[1]},
		} {
			old := pair.src.Revision
			got := pair.got
			if !bytes.Equal(got.VaultID, old.VaultID) ||
				!bytes.Equal(got.FileID, old.FileID) ||
				!bytes.Equal(got.ParentID, pair.src.ID) ||
				!bytes.Equal(got.BlobID, old.BlobID) ||
				!bytes.Equal(got.BlobHash, old.BlobHash) ||
				got.BlobSize != old.BlobSize ||
				!bytes.Equal(got.EncryptedMeta, old.EncryptedMeta) ||
				!bytes.Equal(got.PathHash, old.PathHash) ||
				!bytes.Equal(got.ShareRootID, old.ShareRootID) ||
				got.IsDeleted != old.IsDeleted ||
				got.Epoch != old.Epoch ||
				!bytes.Equal(got.AuthorKey, env.ownKey) ||
				got.FileVersion != old.FileVersion+1 {
				t.Errorf("rev[%d] fields mismatch: got %+v from %+v", idx, got, old)
			}
			unsigned := *got
			unsigned.Signature = nil
			wantSig := computeTestSig(env.ownKey, env.format.GetRevisionMessage(&unsigned))
			if !bytes.Equal(got.Signature, wantSig) {
				t.Errorf("rev[%d] signature mismatch", idx)
			}
		}
	})

	t.Run("handles SignAsDevice error, Commit error, errNoConflict, errUnknownConflict, partial and total conflicts", func(t *testing.T) {
		t.Parallel()
		env := newEndorseEnv()
		h1 := env.buildStoredRevision(env.remote, []byte("f1"), env.revokedKey, 1, false)
		h2 := env.buildStoredRevision(env.remote, []byte("f2"), env.revokedKey, 1, false)

		env.id.signErr = sentinel
		if err := NewEndorse(env.deps).commit(t.Context(), env.remote, env.ownKey, []*note.StoredRevision{h1}); !errors.Is(err, sentinel) {
			t.Fatalf("sign err = %v, want %v", err, sentinel)
		}
		if len(env.revs.commitCalls) != 0 {
			t.Fatalf("commit should not run after sign error")
		}
		env.id.signErr = nil

		env.revs.commitFn = func(_ int, _ []byte, _ []*note.Revision) (note.CommitResult, error) {
			return note.CommitResult{}, sentinel
		}
		if err := NewEndorse(env.deps).commit(t.Context(), env.remote, env.ownKey, []*note.StoredRevision{h1}); !errors.Is(err, sentinel) {
			t.Fatalf("commit err = %v, want %v", err, sentinel)
		}

		env.revs.commitFn = func(_ int, _ []byte, _ []*note.Revision) (note.CommitResult, error) {
			return note.CommitResult{IsCommitted: false, Conflicts: nil}, nil
		}
		if err := NewEndorse(env.deps).commit(t.Context(), env.remote, env.ownKey, []*note.StoredRevision{h1}); !errors.Is(err, errNoConflict) {
			t.Fatalf("no conflict err = %v, want %v", err, errNoConflict)
		}

		env.revs.commitFn = func(_ int, _ []byte, _ []*note.Revision) (note.CommitResult, error) {
			return note.CommitResult{IsCommitted: false, Conflicts: []note.RevisionConflict{{FileID: []byte("stranger")}}}, nil
		}
		if err := NewEndorse(env.deps).commit(t.Context(), env.remote, env.ownKey, []*note.StoredRevision{h1}); !errors.Is(err, errUnknownConflict) {
			t.Fatalf("unknown conflict err = %v, want %v", err, errUnknownConflict)
		}

		// Partial conflict drops f1 and retries with f2 only.
		env.revs.commitCalls = nil
		env.revs.commitFn = func(call int, _ []byte, _ []*note.Revision) (note.CommitResult, error) {
			if call == 1 {
				return note.CommitResult{IsCommitted: false, Conflicts: []note.RevisionConflict{{FileID: []byte("f1")}}}, nil
			}
			return note.CommitResult{IsCommitted: true}, nil
		}
		if err := NewEndorse(env.deps).commit(t.Context(), env.remote, env.ownKey, []*note.StoredRevision{h1, h2}); err != nil {
			t.Fatalf("partial conflict err = %v, want nil", err)
		}
		if len(env.revs.commitCalls) != 2 || len(env.revs.commitCalls[1].revisions) != 1 || !bytes.Equal(env.revs.commitCalls[1].revisions[0].FileID, []byte("f2")) {
			t.Fatalf("retry commit = %+v, want [f2]", env.revs.commitCalls)
		}

		// All files conflicting exits loop cleanly with nil.
		env.revs.commitCalls = nil
		env.revs.commitFn = func(_ int, _ []byte, _ []*note.Revision) (note.CommitResult, error) {
			return note.CommitResult{
				IsCommitted: false,
				Conflicts:   []note.RevisionConflict{{FileID: []byte("f1")}, {FileID: []byte("f2")}},
			}, nil
		}
		if err := NewEndorse(env.deps).commit(t.Context(), env.remote, env.ownKey, []*note.StoredRevision{h1, h2}); err != nil {
			t.Fatalf("all conflicting err = %v, want nil", err)
		}
		if len(env.revs.commitCalls) != 1 {
			t.Fatalf("commit calls = %d, want 1", len(env.revs.commitCalls))
		}
	})
}

func TestEndorse_ConfirmVaultBatchingAndRounds(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("final check error")

	t.Run("batches heads by note.BatchFiles", func(t *testing.T) {
		t.Parallel()
		env := newEndorseEnv()
		total := note.BatchFiles + 5
		heads := make([]*note.StoredRevision, total)
		for i := range total {
			heads[i] = env.buildStoredRevision(env.remote, fmt.Appendf(nil, "file-%03d", i), env.revokedKey, 1, false)
		}
		env.revs.getPageFn = func(call int, _ []byte, _ uint64, _ uint32) (note.RevisionPage, error) {
			if call == 1 {
				return note.RevisionPage{Changes: heads, NextSeq: uint64(total)}, nil
			}
			return note.RevisionPage{}, nil
		}

		if err := NewEndorse(env.deps).confirmVault(t.Context(), env.remote, env.ownKey, [][]byte{env.revokedKey}); err != nil {
			t.Fatalf("confirmVault = %v, want nil", err)
		}
		if len(env.revs.commitCalls) != 2 {
			t.Fatalf("commit calls = %d, want 2", len(env.revs.commitCalls))
		}
		if len(env.revs.commitCalls[0].revisions) != note.BatchFiles || len(env.revs.commitCalls[1].revisions) != 5 {
			t.Fatalf("batch sizes = (%d, %d), want (%d, 5)", len(env.revs.commitCalls[0].revisions), len(env.revs.commitCalls[1].revisions), note.BatchFiles)
		}
	})

	t.Run("runs maxRounds then checks remaining heads for nil, ErrNotEndorsed, or error", func(t *testing.T) {
		t.Parallel()
		head := newEndorseEnv().buildStoredRevision(newEndorseEnv().remote, []byte("f1"), newEndorseEnv().revokedKey, 1, false)

		// Cleared right after the 3rd round -> final check finds 0 heads -> nil.
		envOK := newEndorseEnv()
		envOK.revs.getPageFn = func(call int, _ []byte, _ uint64, _ uint32) (note.RevisionPage, error) {
			if call <= maxRounds {
				return note.RevisionPage{Changes: []*note.StoredRevision{head}, NextSeq: uint64(call)}, nil
			}
			return note.RevisionPage{}, nil
		}
		if err := NewEndorse(envOK.deps).confirmVault(t.Context(), envOK.remote, envOK.ownKey, [][]byte{envOK.revokedKey}); err != nil {
			t.Fatalf("cleared after maxRounds = %v, want nil", err)
		}
		if len(envOK.revs.commitCalls) != maxRounds || len(envOK.revs.pageCalls) != maxRounds+1 {
			t.Fatalf("calls = (commits:%d, pages:%d), want (%d, %d)", len(envOK.revs.commitCalls), len(envOK.revs.pageCalls), maxRounds, maxRounds+1)
		}

		// Still present after maxRounds -> ErrNotEndorsed.
		envBusy := newEndorseEnv()
		envBusy.revs.getPageFn = func(call int, _ []byte, _ uint64, _ uint32) (note.RevisionPage, error) {
			return note.RevisionPage{Changes: []*note.StoredRevision{head}, NextSeq: uint64(call)}, nil
		}
		if err := NewEndorse(envBusy.deps).confirmVault(t.Context(), envBusy.remote, envBusy.ownKey, [][]byte{envBusy.revokedKey}); !errors.Is(err, ErrNotEndorsed) {
			t.Fatalf("still present = %v, want ErrNotEndorsed", err)
		}
		if len(envBusy.revs.commitCalls) != maxRounds || len(envBusy.revs.pageCalls) != maxRounds+1 {
			t.Fatalf("busy calls = (commits:%d, pages:%d), want (%d, %d)", len(envBusy.revs.commitCalls), len(envBusy.revs.pageCalls), maxRounds, maxRounds+1)
		}

		// Final listHeads error propagates.
		envErr := newEndorseEnv()
		envErr.revs.getPageFn = func(call int, _ []byte, _ uint64, _ uint32) (note.RevisionPage, error) {
			if call <= maxRounds {
				return note.RevisionPage{Changes: []*note.StoredRevision{head}, NextSeq: uint64(call)}, nil
			}
			return note.RevisionPage{}, sentinel
		}
		if err := NewEndorse(envErr.deps).confirmVault(t.Context(), envErr.remote, envErr.ownKey, [][]byte{envErr.revokedKey}); !errors.Is(err, sentinel) {
			t.Fatalf("final check err = %v, want %v", err, sentinel)
		}
	})

	t.Run("stops on commit error inside round", func(t *testing.T) {
		t.Parallel()
		env := newEndorseEnv()
		head := env.buildStoredRevision(env.remote, []byte("f1"), env.revokedKey, 1, false)
		env.revs.getPageFn = func(_ int, _ []byte, _ uint64, _ uint32) (note.RevisionPage, error) {
			return note.RevisionPage{Changes: []*note.StoredRevision{head}, NextSeq: 1}, nil
		}
		env.revs.commitFn = func(_ int, _ []byte, _ []*note.Revision) (note.CommitResult, error) {
			return note.CommitResult{}, sentinel
		}
		if err := NewEndorse(env.deps).confirmVault(t.Context(), env.remote, env.ownKey, [][]byte{env.revokedKey}); !errors.Is(err, sentinel) {
			t.Fatalf("commit err = %v, want %v", err, sentinel)
		}
		if len(env.revs.pageCalls) != 1 {
			t.Fatalf("page calls = %d, want 1", len(env.revs.pageCalls))
		}
	})
}

func TestWithoutConflicts(t *testing.T) {
	t.Parallel()
	r1 := &note.Revision{FileID: []byte("a")}
	r2 := &note.Revision{FileID: []byte("b")}
	r3 := &note.Revision{FileID: []byte("c")}

	rest := withoutConflicts([]*note.Revision{r1, r2, r3}, []note.RevisionConflict{
		{FileID: []byte("b")},
		{FileID: []byte("z")},
	})
	if len(rest) != 2 || rest[0] != r1 || rest[1] != r3 {
		t.Fatalf("withoutConflicts = %+v, want [r1, r3]", rest)
	}
}
