package endorse

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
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

type stubShares struct {
	roots []domainshare.Root
	err   error
	calls [][]byte
}

func (s *stubShares) ReadRemote(_ context.Context, remote []byte) ([]domainshare.Root, error) {
	s.calls = append(s.calls, bytes.Clone(remote))
	return s.roots, s.err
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
	target     vault
	id         *stubIdentity
	shares     *stubShares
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
	shares := &stubShares{}
	revs := &stubRevisions{}
	format := &stubFormat{}
	deps := Deps{Identity: id, Bodies: syncformat.NewCatalogBodies(), Shares: shares, Revisions: revs, Format: format, Metas: syncformat.New(), Random: rand.Reader}
	target := vault{remote: remote, keys: []vaultlink.VaultKey{{Epoch: 3, Key: bytes.Repeat([]byte{0x03}, 32)}}, roots: nil}

	return &endorseEnv{
		ownKey: ownKey, revokedKey: revokedKey, otherKey: otherKey, remote: remote, target: target,
		id: id, shares: shares, revs: revs, format: format, deps: deps,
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
		IsDeleted:     isDeleted,
		Epoch:         3,
		AuthorKey:     authorKey,
		FileVersion:   version,
	}
	rev.Signature = computeTestSig(authorKey, e.format.GetRevisionMessage(rev))
	id := e.format.GetRevisionID(rev)
	return &note.StoredRevision{Revision: rev, ID: id[:], Seq: version}
}

func TestEndorse_ExecuteWithNoRevokedDeviceCallsNoPort(t *testing.T) {
	t.Parallel()
	env := newEndorseEnv()
	if err := NewEndorse(env.deps).Execute(t.Context(), nil); err != nil {
		t.Fatalf("Execute(nil) = %v, want nil", err)
	}
	if env.id.idCalls != 0 {
		t.Fatalf("identity calls = %d, want 0", env.id.idCalls)
	}
}

func TestEndorse_ExecuteReturnsTheErrorOfTheIdentity(t *testing.T) {
	t.Parallel()
	env := newEndorseEnv()
	sentinel := errors.New("no identity")
	env.id.idErr = sentinel
	if err := NewEndorse(env.deps).Execute(t.Context(), [][]byte{env.revokedKey}); !errors.Is(err, sentinel) {
		t.Fatalf("Execute = %v, want %v", err, sentinel)
	}
}

func TestEndorse_SignVaultReadsTheSharesOfTheVault(t *testing.T) {
	t.Parallel()
	env := newEndorseEnv()
	shareID := bytes.Repeat([]byte{0x5a}, 16)
	env.shares.roots = []domainshare.Root{{ID: shareID, Epoch: 3}}
	head := env.buildStoredRevision(env.remote, []byte("soup"), env.revokedKey, 1, false)
	head.Revision.ShareRootID = shareID
	head.Revision.Signature = computeTestSig(env.revokedKey, env.format.GetRevisionMessage(head.Revision))
	env.revs.getPageFn = func(call int, _ []byte, _ uint64, _ uint32) (note.RevisionPage, error) {
		if call == 1 {
			return note.RevisionPage{Changes: []*note.StoredRevision{head}, NextSeq: 1}, nil
		}
		return note.RevisionPage{}, nil
	}

	if err := NewEndorse(env.deps).signVault(t.Context(), env.target, env.ownKey, [][]byte{env.revokedKey}); err != nil {
		t.Fatalf("signVault = %v, want nil", err)
	}
	if len(env.shares.calls) != 1 || !bytes.Equal(env.shares.calls[0], env.remote) {
		t.Fatalf("ReadRemote calls = %x, want one for %x", env.shares.calls, env.remote)
	}
	if len(env.revs.commitCalls) != 1 || !bytes.Equal(env.revs.commitCalls[0].revisions[0].ShareRootID, shareID) {
		t.Fatalf("commits = %+v, want the share file endorsed", env.revs.commitCalls)
	}
}

func TestEndorse_SignVaultReturnsTheErrorOfTheShares(t *testing.T) {
	t.Parallel()
	env := newEndorseEnv()
	sentinel := errors.New("share log")
	env.shares.err = sentinel
	if err := NewEndorse(env.deps).signVault(t.Context(), env.target, env.ownKey, [][]byte{env.revokedKey}); !errors.Is(err, sentinel) {
		t.Fatalf("signVault = %v, want %v", err, sentinel)
	}
	if len(env.revs.pageCalls) != 0 {
		t.Fatalf("page calls = %d, want none after the shares failed", len(env.revs.pageCalls))
	}
}

func TestGetLastEntries(t *testing.T) {
	t.Parallel()
	first := &vaultlink.CatalogEntry{Version: 1, VaultID: []byte("a")}
	second := &vaultlink.CatalogEntry{Version: 2, VaultID: []byte("b")}
	third := &vaultlink.CatalogEntry{Version: 3, VaultID: []byte("a")}

	last := getLastEntries([]*vaultlink.CatalogEntry{first, second, third})
	if len(last) != 2 || last[0] != third || last[1] != second {
		t.Fatalf("getLastEntries = %+v, want [a at 3, b at 2]", last)
	}
}

func TestEndorse_ListHeadsSkipsTheFilesOfAClosedOrUnknownShare(t *testing.T) {
	t.Parallel()
	env := newEndorseEnv()
	open, closed, unknown := bytes.Repeat([]byte{0x01}, 16), bytes.Repeat([]byte{0x02}, 16), bytes.Repeat([]byte{0x03}, 16)
	env.target.roots = map[string]domainshare.Root{
		string(open): {ID: open, IsClosed: false}, string(closed): {ID: closed, IsClosed: true},
	}
	var heads []*note.StoredRevision
	for _, one := range []struct {
		file  string
		share []byte
	}{{"vault", nil}, {"open", open}, {"closed", closed}, {"unknown", unknown}} {
		head := env.buildStoredRevision(env.remote, []byte(one.file), env.revokedKey, 1, false)
		head.Revision.ShareRootID = one.share
		head.Revision.Signature = computeTestSig(env.revokedKey, env.format.GetRevisionMessage(head.Revision))
		heads = append(heads, head)
	}
	env.revs.getPageFn = func(_ int, _ []byte, _ uint64, _ uint32) (note.RevisionPage, error) {
		return note.RevisionPage{Changes: heads, NextSeq: 4}, nil
	}

	found, err := NewEndorse(env.deps).listHeads(t.Context(), env.target, [][]byte{env.revokedKey})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 || string(found[0].Revision.FileID) != "vault" || string(found[1].Revision.FileID) != "open" {
		t.Fatalf("heads = %+v, want the vault file and the file of the open share", found)
	}
}

func newMeta(path string) note.Meta {
	return note.Meta{Path: path, Size: 7, MTime: 1, Hash: "hash", Key: bytes.Repeat([]byte{0x07}, 32), Kind: note.KindMarkdown}
}

func TestEndorse_SealMetaUsesTheNewestKeyForAVaultFile(t *testing.T) {
	t.Parallel()
	env := newEndorseEnv()
	older, newer := [32]byte(bytes.Repeat([]byte{0x01}, 32)), [32]byte(bytes.Repeat([]byte{0x02}, 32))
	env.target.keys = []vaultlink.VaultKey{{Epoch: 0, Key: older[:]}, {Epoch: 4, Key: newer[:]}}
	sealed, err := syncformat.New().SealVaultMeta(rand.Reader, older, env.remote, []byte("list"), newMeta("Shopping list.md"))
	if err != nil {
		t.Fatal(err)
	}
	old := &note.Revision{VaultID: env.remote, FileID: []byte("list"), EncryptedMeta: sealed, Epoch: 0}

	meta, epoch, err := NewEndorse(env.deps).sealMeta(env.target, old)
	if err != nil || epoch != 4 {
		t.Fatalf("sealMeta = epoch %d, %v, want epoch 4", epoch, err)
	}
	opened, err := syncformat.New().OpenVaultMeta(newer, env.remote, []byte("list"), meta)
	if err != nil || opened.Path != "Shopping list.md" {
		t.Fatalf("the new metadata opens to %+v, %v, want the metadata of the head", opened, err)
	}
}

type stubRotation struct {
	keys  []vaultlink.VaultKey
	err   error
	calls int
}

func (s *stubRotation) RotateRemote(context.Context, []byte) ([]vaultlink.VaultKey, error) {
	s.calls++
	return s.keys, s.err
}

func (e *endorseEnv) stageHeadOf(t *testing.T, key [32]byte, path string) {
	t.Helper()
	head := e.buildStoredRevision(e.remote, []byte("list"), e.revokedKey, 1, false)
	sealed, err := syncformat.New().SealVaultMeta(rand.Reader, key, e.remote, []byte("list"), newMeta(path))
	if err != nil {
		t.Fatal(err)
	}
	head.Revision.EncryptedMeta = sealed
	head.Revision.Signature = computeTestSig(e.revokedKey, e.format.GetRevisionMessage(head.Revision))
	e.revs.getPageFn = func(int, []byte, uint64, uint32) (note.RevisionPage, error) {
		if len(e.revs.commitCalls) > 0 {
			return note.RevisionPage{}, nil
		}
		return note.RevisionPage{Changes: []*note.StoredRevision{head}, NextSeq: 1}, nil
	}
}

func TestEndorse_GivesAVaultWithAnOlderKeyANewKeyBeforeItSignsItsHeads(t *testing.T) {
	t.Parallel()
	env := newEndorseEnv()
	older, newer := [32]byte(env.target.keys[0].Key), [32]byte(bytes.Repeat([]byte{0x04}, 32))
	env.target.keyEpoch = 4
	rotation := &stubRotation{keys: []vaultlink.VaultKey{{Epoch: 3, Key: older[:]}, {Epoch: 4, Key: newer[:]}}}
	env.deps.Rotation = rotation
	env.stageHeadOf(t, older, "Shopping list.md")

	if err := NewEndorse(env.deps).confirmVault(t.Context(), env.target, env.ownKey, [][]byte{env.revokedKey}); err != nil {
		t.Fatalf("confirmVault = %v, want nil", err)
	}

	if rotation.calls != 1 || len(env.revs.commitCalls) != 1 || len(env.revs.commitCalls[0].revisions) != 1 {
		t.Fatalf("%d rotations and commits %+v, want one rotation and one revision", rotation.calls, env.revs.commitCalls)
	}
	signed := env.revs.commitCalls[0].revisions[0]
	opened, err := syncformat.New().OpenVaultMeta(newer, env.remote, []byte("list"), signed.EncryptedMeta)
	if signed.Epoch != 4 || err != nil || opened.Path != "Shopping list.md" {
		t.Errorf("the revision is at epoch %d and its metadata opens to %+v, %v, want the metadata of the head at epoch 4", signed.Epoch, opened, err)
	}
}

func TestEndorse_SignsNothingWhenTheVaultGetsNoNewKey(t *testing.T) {
	t.Parallel()
	env := newEndorseEnv()
	sentinel := errors.New("the catalog is busy")
	env.target.keyEpoch = 4
	env.deps.Rotation = &stubRotation{err: sentinel}
	env.stageHeadOf(t, [32]byte(env.target.keys[0].Key), "Shopping list.md")

	err := NewEndorse(env.deps).confirmVault(t.Context(), env.target, env.ownKey, [][]byte{env.revokedKey})

	if !errors.Is(err, sentinel) || len(env.revs.commitCalls) != 0 {
		t.Fatalf("confirmVault = %v with %d commits, want the error and no commit", err, len(env.revs.commitCalls))
	}
}

func TestEndorse_GivesNoNewKeyToAVaultWithoutHeadsOfTheRevokedDevice(t *testing.T) {
	t.Parallel()
	env := newEndorseEnv()
	rotation := &stubRotation{}
	env.target.keyEpoch = 4
	env.deps.Rotation = rotation

	if err := NewEndorse(env.deps).confirmVault(t.Context(), env.target, env.ownKey, [][]byte{env.revokedKey}); err != nil || rotation.calls != 0 {
		t.Fatalf("confirmVault = %v with %d rotations, want nil and none", err, rotation.calls)
	}
}

func TestEndorse_SealMetaKeepsTheMetadataOfAVaultFileAtTheNewestEpoch(t *testing.T) {
	t.Parallel()
	env := newEndorseEnv()
	old := &note.Revision{VaultID: env.remote, FileID: []byte("list"), EncryptedMeta: []byte("sealed"), Epoch: 3}
	meta, epoch, err := NewEndorse(env.deps).sealMeta(env.target, old)
	if err != nil || epoch != 3 || !bytes.Equal(meta, old.EncryptedMeta) {
		t.Fatalf("sealMeta = %q at %d, %v, want the same bytes at epoch 3", meta, epoch, err)
	}
}

func TestEndorse_SealMetaMovesARemovalToTheNewestEpoch(t *testing.T) {
	t.Parallel()
	env := newEndorseEnv()
	old := &note.Revision{VaultID: env.remote, FileID: []byte("errands"), IsDeleted: true, Epoch: 1}
	meta, epoch, err := NewEndorse(env.deps).sealMeta(env.target, old)
	if err != nil || epoch != 3 || len(meta) != 0 {
		t.Fatalf("sealMeta = %q at %d, %v, want no metadata at epoch 3", meta, epoch, err)
	}
}

func TestEndorse_SealMetaRefusesAVaultFileWhoseKeyIsUnknownOrWhoseMetadataDoesNotOpen(t *testing.T) {
	t.Parallel()
	env := newEndorseEnv()
	unknown := &note.Revision{VaultID: env.remote, FileID: []byte("list"), EncryptedMeta: []byte("sealed"), Epoch: 1}
	if _, _, err := NewEndorse(env.deps).sealMeta(env.target, unknown); !errors.Is(err, errNoKey) {
		t.Fatalf("sealMeta of an unknown epoch = %v, want %v", err, errNoKey)
	}
	env.target.keys = append(env.target.keys, vaultlink.VaultKey{Epoch: 1, Key: bytes.Repeat([]byte{0x01}, 32)})
	if _, _, err := NewEndorse(env.deps).sealMeta(env.target, unknown); err == nil {
		t.Fatal("sealMeta of metadata that does not open = nil, want an error")
	}
}

func TestEndorse_SealMetaUsesTheCurrentShareKeyForAShareFile(t *testing.T) {
	t.Parallel()
	env := newEndorseEnv()
	shareID := bytes.Repeat([]byte{0x5a}, 16)
	older, current := [32]byte(bytes.Repeat([]byte{0x01}, 32)), [32]byte(bytes.Repeat([]byte{0x02}, 32))
	root := domainshare.Root{ID: shareID, Epoch: 2, Keys: domainshare.Keys{{Epoch: 1, Key: older[:]}, {Epoch: 2, Key: current[:]}}}
	env.target.roots = map[string]domainshare.Root{string(shareID): root}
	sealed, err := syncformat.New().SealShareMeta(rand.Reader, older, shareID, []byte("soup"), 1, newMeta("Soup.md"))
	if err != nil {
		t.Fatal(err)
	}
	old := &note.Revision{VaultID: env.remote, FileID: []byte("soup"), EncryptedMeta: sealed, ShareRootID: shareID, Epoch: 1}

	meta, epoch, err := NewEndorse(env.deps).sealMeta(env.target, old)
	if err != nil || epoch != 2 {
		t.Fatalf("sealMeta = epoch %d, %v, want epoch 2", epoch, err)
	}
	opened, err := syncformat.New().OpenShareMeta(current, shareID, []byte("soup"), 2, meta)
	if err != nil || opened.Path != "Soup.md" {
		t.Fatalf("the new metadata opens to %+v, %v, want the metadata of the head", opened, err)
	}

	removal := &note.Revision{VaultID: env.remote, FileID: []byte("salad"), ShareRootID: shareID, IsDeleted: true, Epoch: 1}
	if meta, epoch, err := NewEndorse(env.deps).sealMeta(env.target, removal); err != nil || epoch != 2 || len(meta) != 0 {
		t.Fatalf("sealMeta of a removal = %q at %d, %v, want no metadata at epoch 2", meta, epoch, err)
	}
	current2 := &note.Revision{VaultID: env.remote, FileID: []byte("bread"), EncryptedMeta: []byte("sealed"), ShareRootID: shareID, Epoch: 2}
	if meta, epoch, err := NewEndorse(env.deps).sealMeta(env.target, current2); err != nil || epoch != 2 || !bytes.Equal(meta, current2.EncryptedMeta) {
		t.Fatalf("sealMeta at the share epoch = %q at %d, %v, want the same bytes", meta, epoch, err)
	}
	gone := &note.Revision{VaultID: env.remote, FileID: []byte("jam"), EncryptedMeta: []byte("sealed"), ShareRootID: shareID, Epoch: 0}
	if _, _, err := NewEndorse(env.deps).sealMeta(env.target, gone); !errors.Is(err, errNoKey) {
		t.Fatalf("sealMeta of an unknown share epoch = %v, want %v", err, errNoKey)
	}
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

		heads, err := NewEndorse(env.deps).listHeads(t.Context(), env.target, [][]byte{env.revokedKey, revoked2})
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
		if _, err := NewEndorse(env.deps).listHeads(t.Context(), env.target, [][]byte{env.revokedKey}); !errors.Is(err, sentinel) {
			t.Fatalf("GetPage err = %v, want %v", err, sentinel)
		}

		env.revs.getPageFn = func(_ int, _ []byte, _ uint64, _ uint32) (note.RevisionPage, error) {
			return note.RevisionPage{NextSeq: 5, HasMore: true}, nil
		}
		env.format.checkPageFn = func(_ int, _, _ uint64, _ bool) error { return sentinel }
		if _, err := NewEndorse(env.deps).listHeads(t.Context(), env.target, [][]byte{env.revokedKey}); !errors.Is(err, sentinel) {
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

		if err := NewEndorse(env.deps).commit(t.Context(), env.target, env.ownKey, []*note.StoredRevision{headLive, headDel}); err != nil {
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
		if err := NewEndorse(env.deps).commit(t.Context(), env.target, env.ownKey, []*note.StoredRevision{h1}); !errors.Is(err, sentinel) {
			t.Fatalf("sign err = %v, want %v", err, sentinel)
		}
		if len(env.revs.commitCalls) != 0 {
			t.Fatalf("commit should not run after sign error")
		}
		env.id.signErr = nil

		env.revs.commitFn = func(_ int, _ []byte, _ []*note.Revision) (note.CommitResult, error) {
			return note.CommitResult{}, sentinel
		}
		if err := NewEndorse(env.deps).commit(t.Context(), env.target, env.ownKey, []*note.StoredRevision{h1}); !errors.Is(err, sentinel) {
			t.Fatalf("commit err = %v, want %v", err, sentinel)
		}

		env.revs.commitFn = func(_ int, _ []byte, _ []*note.Revision) (note.CommitResult, error) {
			return note.CommitResult{IsCommitted: false, Conflicts: nil}, nil
		}
		if err := NewEndorse(env.deps).commit(t.Context(), env.target, env.ownKey, []*note.StoredRevision{h1}); !errors.Is(err, errNoConflict) {
			t.Fatalf("no conflict err = %v, want %v", err, errNoConflict)
		}

		env.revs.commitFn = func(_ int, _ []byte, _ []*note.Revision) (note.CommitResult, error) {
			return note.CommitResult{IsCommitted: false, Conflicts: []note.RevisionConflict{{FileID: []byte("stranger")}}}, nil
		}
		if err := NewEndorse(env.deps).commit(t.Context(), env.target, env.ownKey, []*note.StoredRevision{h1}); !errors.Is(err, errUnknownConflict) {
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
		if err := NewEndorse(env.deps).commit(t.Context(), env.target, env.ownKey, []*note.StoredRevision{h1, h2}); err != nil {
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
		if err := NewEndorse(env.deps).commit(t.Context(), env.target, env.ownKey, []*note.StoredRevision{h1, h2}); err != nil {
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
				return note.RevisionPage{Changes: heads, NextSeq: checkedint.ClampUint64(total)}, nil
			}
			return note.RevisionPage{}, nil
		}

		if err := NewEndorse(env.deps).confirmVault(t.Context(), env.target, env.ownKey, [][]byte{env.revokedKey}); err != nil {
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
				return note.RevisionPage{Changes: []*note.StoredRevision{head}, NextSeq: checkedint.ClampUint64(call)}, nil
			}
			return note.RevisionPage{}, nil
		}
		if err := NewEndorse(envOK.deps).confirmVault(t.Context(), envOK.target, envOK.ownKey, [][]byte{envOK.revokedKey}); err != nil {
			t.Fatalf("cleared after maxRounds = %v, want nil", err)
		}
		if len(envOK.revs.commitCalls) != maxRounds || len(envOK.revs.pageCalls) != maxRounds+1 {
			t.Fatalf("calls = (commits:%d, pages:%d), want (%d, %d)", len(envOK.revs.commitCalls), len(envOK.revs.pageCalls), maxRounds, maxRounds+1)
		}

		// Still present after maxRounds -> ErrNotEndorsed.
		envBusy := newEndorseEnv()
		envBusy.revs.getPageFn = func(call int, _ []byte, _ uint64, _ uint32) (note.RevisionPage, error) {
			return note.RevisionPage{Changes: []*note.StoredRevision{head}, NextSeq: checkedint.ClampUint64(call)}, nil
		}
		if err := NewEndorse(envBusy.deps).confirmVault(t.Context(), envBusy.target, envBusy.ownKey, [][]byte{envBusy.revokedKey}); !errors.Is(err, ErrNotEndorsed) {
			t.Fatalf("still present = %v, want ErrNotEndorsed", err)
		}
		if len(envBusy.revs.commitCalls) != maxRounds || len(envBusy.revs.pageCalls) != maxRounds+1 {
			t.Fatalf("busy calls = (commits:%d, pages:%d), want (%d, %d)", len(envBusy.revs.commitCalls), len(envBusy.revs.pageCalls), maxRounds, maxRounds+1)
		}

		// Final listHeads error propagates.
		envErr := newEndorseEnv()
		envErr.revs.getPageFn = func(call int, _ []byte, _ uint64, _ uint32) (note.RevisionPage, error) {
			if call <= maxRounds {
				return note.RevisionPage{Changes: []*note.StoredRevision{head}, NextSeq: checkedint.ClampUint64(call)}, nil
			}
			return note.RevisionPage{}, sentinel
		}
		if err := NewEndorse(envErr.deps).confirmVault(t.Context(), envErr.target, envErr.ownKey, [][]byte{envErr.revokedKey}); !errors.Is(err, sentinel) {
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
		if err := NewEndorse(env.deps).confirmVault(t.Context(), env.target, env.ownKey, [][]byte{env.revokedKey}); !errors.Is(err, sentinel) {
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
