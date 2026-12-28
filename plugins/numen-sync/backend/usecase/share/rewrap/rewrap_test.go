package rewrap

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/receivetest"
)

const testVault domain.VaultID = "vault-rewrap"

var errFake = errors.New("fake failure")

type fakeLinks struct {
	ports.Links
	link vaultlink.Link
	err  error
}

func (f *fakeLinks) ReadLink(context.Context, domain.VaultID) (vaultlink.Link, error) {
	return f.link, f.err
}

// secondIdentity fails the second read of the identity with err.
type secondIdentity struct {
	*receivetest.Identity
	err   error
	calls int
}

func (f *secondIdentity) GetPublicIdentity(ctx context.Context) (session.Identity, error) {
	f.calls++
	if f.calls == 2 {
		return session.Identity{}, f.err
	}
	return f.Identity.GetPublicIdentity(ctx)
}

// fakeRevisions records the batches it is sent and commits them, or answers with commit.
type fakeRevisions struct {
	receivetest.Revisions
	commit  func(call int) (note.CommitResult, error)
	batches [][]*note.Revision
}

func (f *fakeRevisions) Commit(_ context.Context, _ []byte, revisions []*note.Revision) (note.CommitResult, error) {
	f.batches = append(f.batches, slices.Clone(revisions))
	if f.commit != nil {
		return f.commit(len(f.batches))
	}
	return note.CommitResult{IsCommitted: true}, nil
}

type rewrapHarness struct {
	device    []byte
	remote    []byte
	vaultKeys [2][32]byte
	root      domainshare.Root
	shareKey  [32]byte
	links     *fakeLinks
	crypto    *receivetest.Crypto
	identity  *receivetest.Identity
	chain     *receivetest.Chain
	revisions *fakeRevisions
	format    *receivetest.RevisionFormat
	deps      Deps
}

func newRewrapHarness(t *testing.T) *rewrapHarness {
	t.Helper()
	person := receivetest.NewPerson(t)
	h := &rewrapHarness{
		device: person.Device.Public().Sign, remote: bytes.Repeat([]byte{0x33}, 16),
		vaultKeys: [2][32]byte{[32]byte(bytes.Repeat([]byte{0x10}, 32)), [32]byte(bytes.Repeat([]byte{0x11}, 32))},
		shareKey:  [32]byte(bytes.Repeat([]byte{0x7a}, 32)),
		crypto:    &receivetest.Crypto{}, chain: &receivetest.Chain{Bytes: person.Chain.Bytes()},
		revisions: &fakeRevisions{}, format: &receivetest.RevisionFormat{},
	}
	h.root = domainshare.Root{ID: bytes.Repeat([]byte{5}, 16), VaultID: h.remote, Folder: "Docs", Keys: domainshare.Keys{}.Add(0, h.shareKey), Version: 1}
	h.links = &fakeLinks{link: vaultlink.Link{
		RemoteVaultID: hex.EncodeToString(h.remote), SealedKey: h.vaultKeys[0][:], LaterKeys: []vaultlink.SealedKey{{Epoch: 1, Sealed: h.vaultKeys[1][:]}},
	}}
	h.identity = &receivetest.Identity{Pub: session.Identity{DeviceSignKey: h.device, Chain: person.Chain.Bytes()}}
	h.deps = Deps{
		Links: h.links, Crypto: h.crypto, Identity: h.identity, Chain: h.chain, Revisions: h.revisions, RevisionFormat: h.format,
		Metas: syncformat.New(), Random: rand.Reader,
	}
	return h
}

func (h *rewrapHarness) rewrap(t *testing.T) error {
	t.Helper()
	return NewRewrap(h.deps).Execute(t.Context(), testVault, h.root)
}

func (h *rewrapHarness) serve(changes ...*note.StoredRevision) {
	h.revisions.Pages = []note.RevisionPage{{Changes: changes, NextSeq: 1, HasMore: false}}
}

func (h *rewrapHarness) storeRevision(t *testing.T, id byte, path string, version uint64, change func(rev *note.Revision)) *note.StoredRevision {
	t.Helper()
	return h.storeRevisionOf(t, bytes.Repeat([]byte{id}, 16), path, version, change)
}

func (h *rewrapHarness) storeRevisionOf(t *testing.T, fileID []byte, path string, version uint64, change func(rev *note.Revision)) *note.StoredRevision {
	t.Helper()
	rev := &note.Revision{
		VaultID: h.remote, FileID: fileID, BlobID: []byte("blob-id"), BlobHash: []byte("blob-hash"), BlobSize: 42, PathHash: []byte("path-hash"),
		EncryptedMeta: h.sealMeta(t, fileID, path, h.vaultKeys[0]), AuthorKey: h.device, FileVersion: version,
	}
	if change != nil {
		change(rev)
	}
	return h.format.Store(rev, version)
}

func (h *rewrapHarness) sealMeta(t *testing.T, fileID []byte, path string, key [32]byte) []byte {
	t.Helper()
	sealed, err := syncformat.New().SealVaultMeta(rand.Reader, key, h.remote, fileID, note.Meta{
		Path: path, Size: 42, MTime: 1000, Hash: "abc", Key: bytes.Repeat([]byte{50}, 32), Kind: note.KindMarkdown,
	})
	if err != nil {
		t.Fatal(err)
	}
	return sealed
}

func newConflict(head *note.StoredRevision) note.RevisionConflict {
	return note.RevisionConflict{FileID: head.Revision.FileID, Kind: note.ConflictParentMismatch, Head: head}
}

func TestRewrap_SealsTheFilesOfTheFolderWithTheKeyOfTheShare(t *testing.T) {
	t.Parallel()
	h := newRewrapHarness(t)
	want := h.storeRevision(t, 1, "Docs/sub/note.md", 3, func(rev *note.Revision) {
		rev.Epoch, rev.EncryptedMeta = 1, h.sealMeta(t, rev.FileID, "Docs/sub/note.md", h.vaultKeys[1])
	})
	badSignature := h.storeRevision(t, 4, "Docs/badsig.md", 1, nil)
	badSignature.Revision.Signature = make([]byte, 64)
	h.revisions.Pages = []note.RevisionPage{
		{NextSeq: 5, HasMore: true, Changes: []*note.StoredRevision{
			nil, {Revision: nil}, badSignature,
			h.storeRevision(t, 2, "Docs/deleted.md", 1, func(rev *note.Revision) { rev.IsDeleted = true }),
			h.storeRevision(t, 3, "Docs/shared.md", 1, func(rev *note.Revision) { rev.ShareRootID = h.root.ID }),
		}},
		{NextSeq: 9, HasMore: false, Changes: []*note.StoredRevision{
			h.storeRevision(t, 5, "Docs/epoch.md", 1, func(rev *note.Revision) { rev.Epoch = 9 }),
			h.storeRevision(t, 6, "Docs/meta.md", 1, func(rev *note.Revision) { rev.EncryptedMeta = []byte("corrupt") }),
			h.storeRevision(t, 7, "Elsewhere/note.md", 1, nil),
			want,
		}},
	}

	if err := h.rewrap(t); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(h.revisions.Sinces, []uint64{0, 5}) {
		t.Errorf("pages read from %v, want [0 5]", h.revisions.Sinces)
	}
	if len(h.revisions.batches) != 1 || len(h.revisions.batches[0]) != 1 {
		t.Fatalf("batches = %+v, want one batch of one revision", h.revisions.batches)
	}
	got := h.revisions.batches[0][0]
	if !bytes.Equal(got.FileID, want.Revision.FileID) || got.FileVersion != 4 || !bytes.Equal(got.ParentID, want.ID) || !bytes.Equal(got.ShareRootID, h.root.ID) {
		t.Errorf("revision = %+v, want version 4 of the file in the share, after %x", got, want.ID)
	}
	if !bytes.Equal(got.BlobID, want.Revision.BlobID) || !bytes.Equal(got.BlobHash, want.Revision.BlobHash) || got.BlobSize != want.Revision.BlobSize {
		t.Errorf("blob = %q, hash %q, %d bytes, want the blob of the vault revision", got.BlobID, got.BlobHash, got.BlobSize)
	}
	if !h.format.VerifySignature(h.device, got.Signature, h.format.GetRevisionMessage(got)) {
		t.Error("the revision is not signed by this device")
	}
	opened, err := syncformat.New().OpenShareMeta(h.shareKey, h.root.ID, got.FileID, 0, got.EncryptedMeta)
	if err != nil || opened.Path != "sub/note.md" {
		t.Errorf("share meta = (%+v, %v), want the path sub/note.md", opened, err)
	}
}

func TestRewrap_CommitsAHundredFilesAtATime(t *testing.T) {
	t.Parallel()
	h := newRewrapHarness(t)
	changes := make([]*note.StoredRevision, batchSize+5)
	for i := range changes {
		changes[i] = h.storeRevisionOf(t, fmt.Appendf(nil, "file-%011d", i), fmt.Sprintf("Docs/f-%d.md", i), 1, nil)
	}
	h.serve(changes...)

	if err := h.rewrap(t); err != nil {
		t.Fatal(err)
	}
	if len(h.revisions.batches) != 2 || len(h.revisions.batches[0]) != 100 || len(h.revisions.batches[1]) != 5 {
		t.Fatalf("%d batches, want one of 100 files and one of 5", len(h.revisions.batches))
	}
}

func TestRewrap_BuildsAFileAgainAfterItsHeadMoved(t *testing.T) {
	t.Parallel()
	h := newRewrapHarness(t)
	moved := h.storeRevision(t, 2, "Docs/edit.md", 2, nil)
	deleted := h.storeRevision(t, 3, "Docs/gone.md", 2, func(rev *note.Revision) { rev.IsDeleted = true })
	h.serve(h.storeRevision(t, 1, "Docs/keep.md", 1, nil), h.storeRevision(t, 2, "Docs/edit.md", 1, nil), h.storeRevision(t, 3, "Docs/gone.md", 1, nil))
	h.revisions.commit = func(call int) (note.CommitResult, error) {
		return note.CommitResult{IsCommitted: call == 2, Conflicts: []note.RevisionConflict{newConflict(moved), newConflict(deleted)}}, nil
	}

	if err := h.rewrap(t); err != nil {
		t.Fatal(err)
	}
	if len(h.revisions.batches) != 2 || len(h.revisions.batches[1]) != 2 {
		t.Fatalf("batches = %+v, want a second one without the deleted file", h.revisions.batches)
	}
	rebuilt := h.revisions.batches[1][1]
	if !bytes.Equal(rebuilt.FileID, moved.Revision.FileID) || rebuilt.FileVersion != 3 || !bytes.Equal(rebuilt.ParentID, moved.ID) {
		t.Errorf("rebuilt = %+v, want version 3 after the moved head", rebuilt)
	}
}

func TestRewrap_EndsWhenEveryFileInConflictIsDeleted(t *testing.T) {
	t.Parallel()
	h := newRewrapHarness(t)
	h.serve(h.storeRevision(t, 1, "Docs/gone.md", 1, nil))
	deleted := h.storeRevision(t, 1, "Docs/gone.md", 2, func(rev *note.Revision) { rev.IsDeleted = true })
	h.revisions.commit = func(int) (note.CommitResult, error) {
		return note.CommitResult{IsCommitted: false, Conflicts: []note.RevisionConflict{newConflict(deleted)}}, nil
	}

	if err := h.rewrap(t); err != nil || len(h.revisions.batches) != 1 {
		t.Errorf("rewrap = %v after %d commits, want no error after one", err, len(h.revisions.batches))
	}
}

func TestRewrap_EndsAfterThreeConflictsOrOneWithNoAnswer(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		kind        note.ConflictKind
		want        error
		wantCommits int
	}{
		{name: "the head moves each time", kind: note.ConflictParentMismatch, want: domainshare.ErrLogBusy, wantCommits: 3},
		{name: "a path that is taken", kind: note.ConflictPathTaken, want: errUnknownKind, wantCommits: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newRewrapHarness(t)
			head := h.storeRevision(t, 1, "Docs/a.md", 1, nil)
			h.serve(head)
			conflict := newConflict(head)
			conflict.Kind = tt.kind
			h.revisions.commit = func(int) (note.CommitResult, error) {
				return note.CommitResult{IsCommitted: false, Conflicts: []note.RevisionConflict{conflict}}, nil
			}

			if err := h.rewrap(t); !errors.Is(err, tt.want) || len(h.revisions.batches) != tt.wantCommits {
				t.Errorf("rewrap = %v after %d commits, want %v after %d", err, len(h.revisions.batches), tt.want, tt.wantCommits)
			}
		})
	}
}

func TestRewrap_CommitsNothingWhenAStepFails(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change func(h *rewrapHarness)
		want   error
	}{
		{name: "read the link", change: func(h *rewrapHarness) { h.links.err = errFake }, want: errFake},
		{name: "read the remote id", change: func(h *rewrapHarness) { h.links.link.RemoteVaultID = "zz-bad-hex" }, want: hex.InvalidByteError('z')},
		{name: "open the keys of the vault", change: func(h *rewrapHarness) { h.crypto.OpenErr = errFake }, want: errFake},
		{name: "read the identity", change: func(h *rewrapHarness) { h.identity.Err = errFake }, want: errFake},
		{name: "read the identity again", change: func(h *rewrapHarness) {
			h.deps.Identity = &secondIdentity{Identity: h.identity, err: errFake}
		}, want: errFake},
		{name: "read the chain", change: func(h *rewrapHarness) { h.chain.Err = errFake }, want: errFake},
		{name: "find the key of the share", change: func(h *rewrapHarness) { h.root.Epoch = 5 }, want: domainshare.ErrNoKey},
		{name: "read a page", change: func(h *rewrapHarness) { h.revisions.Err = errFake }, want: errFake},
		{name: "go to the next page", change: func(h *rewrapHarness) {
			h.revisions.Pages = []note.RevisionPage{{NextSeq: 0, HasMore: true}}
		}, want: note.ErrPageStuck},
		{name: "seal the meta", change: func(h *rewrapHarness) { h.deps.Random = bytes.NewReader(nil) }, want: io.EOF},
		{name: "sign", change: func(h *rewrapHarness) { h.identity.SignErr = errFake }, want: errFake},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newRewrapHarness(t)
			h.serve(h.storeRevision(t, 1, "Docs/a.md", 1, nil))
			tt.change(h)

			if err := h.rewrap(t); !errors.Is(err, tt.want) || len(h.revisions.batches) != 0 {
				t.Errorf("rewrap = %v after %d commits, want %v and no commit", err, len(h.revisions.batches), tt.want)
			}
		})
	}
}

func TestRewrap_ReturnsTheErrorOfAChainThatDoesNotRead(t *testing.T) {
	t.Parallel()
	h := newRewrapHarness(t)
	h.chain.Bytes = []byte("invalid-chain")

	if err := h.rewrap(t); err == nil || len(h.revisions.Sinces) != 0 {
		t.Errorf("rewrap = %v after %d pages, want an error and no page", err, len(h.revisions.Sinces))
	}
}

func TestRewrap_ReturnsTheErrorOfACommit(t *testing.T) {
	t.Parallel()
	h := newRewrapHarness(t)
	h.serve(h.storeRevision(t, 1, "Docs/a.md", 1, nil))
	h.revisions.commit = func(int) (note.CommitResult, error) { return note.CommitResult{}, errFake }

	if err := h.rewrap(t); !errors.Is(err, errFake) {
		t.Errorf("rewrap = %v, want %v", err, errFake)
	}
}

func TestRewrap_ReturnsTheErrorOfBuildingAMovedFile(t *testing.T) {
	t.Parallel()
	h := newRewrapHarness(t)
	head := h.storeRevision(t, 1, "Docs/a.md", 1, nil)
	h.serve(head)
	random := bytes.NewReader(make([]byte, 1024))
	h.deps.Random = random
	h.revisions.commit = func(int) (note.CommitResult, error) {
		random.Reset(nil)
		return note.CommitResult{IsCommitted: false, Conflicts: []note.RevisionConflict{newConflict(head)}}, nil
	}

	if err := h.rewrap(t); !errors.Is(err, io.EOF) || len(h.revisions.batches) != 1 {
		t.Errorf("rewrap = %v after %d commits, want %v after one", err, len(h.revisions.batches), io.EOF)
	}
}
