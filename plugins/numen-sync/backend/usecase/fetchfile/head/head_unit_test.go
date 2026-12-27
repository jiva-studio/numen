package head

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/receivetest"
)

const testPath = "Guide.pdf"

var errFakeRead = errors.New("fake read failure")

type fakeShares struct {
	roots []share.Root
	err   error
}

func (f *fakeShares) Execute(context.Context, domain.VaultID) ([]share.Root, error) {
	return f.roots, f.err
}

type headHarness struct {
	device    []byte
	remoteID  []byte
	fileID    []byte
	vaultKey  [32]byte
	keys      []vaultlink.VaultKey
	hash      string
	revisions *receivetest.Revisions
	format    *receivetest.RevisionFormat
	shares    *fakeShares
	identity  *receivetest.Identity
	chain     *receivetest.Chain
	deps      Deps
}

// newHeadHarness returns a vault whose server serves one revision of the file, sealed with the key of the vault.
func newHeadHarness(t *testing.T) *headHarness {
	t.Helper()
	person := receivetest.NewPerson(t)
	h := &headHarness{
		device: person.Device.Public().Sign, remoteID: bytes.Repeat([]byte{0x33}, 16), fileID: bytes.Repeat([]byte{0x44}, 16),
		vaultKey: [32]byte(bytes.Repeat([]byte{0x10}, 32)), hash: note.Hash([]byte("the guide")),
		revisions: &receivetest.Revisions{}, format: &receivetest.RevisionFormat{}, shares: &fakeShares{},
		chain: &receivetest.Chain{Bytes: person.Chain.Bytes()},
	}
	h.identity = &receivetest.Identity{Pub: session.Identity{DeviceSignKey: h.device, Chain: person.Chain.Bytes()}}
	h.keys = []vaultlink.VaultKey{{Epoch: 0, Key: h.vaultKey[:]}}
	h.serve(h.storeRevision(t, h.fileID, 0, h.vaultKey))
	h.deps = Deps{Revisions: h.revisions, Format: h.format, Metas: syncformat.New(), Shares: h.shares, Identity: h.identity, Chain: h.chain}
	return h
}

func (h *headHarness) serve(changes ...*note.StoredRevision) {
	h.revisions.Pages = []note.RevisionPage{{Changes: changes, NextSeq: 1, HasMore: false}}
}

func (h *headHarness) getMeta() note.Meta {
	return note.Meta{Path: testPath, Size: 9, Hash: h.hash, Key: bytes.Repeat([]byte{0x70}, 32), Kind: note.KindBinary}
}

func (h *headHarness) sealMeta(t *testing.T, fileID []byte, key [32]byte, meta note.Meta) []byte {
	t.Helper()
	sealed, err := syncformat.New().SealVaultMeta(rand.Reader, key, h.remoteID, fileID, meta)
	if err != nil {
		t.Fatal(err)
	}
	return sealed
}

func (h *headHarness) storeRevision(t *testing.T, fileID []byte, epoch uint32, key [32]byte) *note.StoredRevision {
	t.Helper()
	return h.format.Store(&note.Revision{
		VaultID: h.remoteID, FileID: fileID, EncryptedMeta: h.sealMeta(t, fileID, key, h.getMeta()), Epoch: epoch, AuthorKey: h.device, FileVersion: 1,
	}, 1)
}

func (h *headHarness) read(t *testing.T) (*note.Revision, note.Meta, error) {
	t.Helper()
	file := ports.AbsentHead{Vault: "vault-head", Remote: h.remoteID, Path: testPath, FileID: h.fileID, Hash: h.hash}
	return NewReadHead(h.deps).Execute(t.Context(), file, h.keys)
}

func (h *headHarness) checkHead(t *testing.T, want *note.Revision) {
	t.Helper()
	rev, meta, err := h.read(t)
	if err != nil {
		t.Fatalf("read the head: %v", err)
	}
	if rev != want || meta.Path != testPath || meta.Hash != h.hash {
		t.Errorf("head = %+v with meta %+v, want the revision %+v of the file", rev, meta, want)
	}
}

func TestReadHead_ReturnsTheErrorOfTheDevicesOfTheAccount(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change func(t *testing.T, h *headHarness)
		want   error
	}{
		{name: "the identity", change: func(t *testing.T, h *headHarness) {
			t.Helper()
			h.identity.Err = errFakeRead
		}, want: errFakeRead},
		{name: "the chain of the server", change: func(t *testing.T, h *headHarness) {
			t.Helper()
			h.chain.Err = errFakeRead
		}, want: errFakeRead},
		{name: "a chain of another account", change: func(t *testing.T, h *headHarness) {
			t.Helper()
			h.chain.Bytes = receivetest.NewPerson(t).Chain.Bytes()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newHeadHarness(t)
			tt.change(t, h)

			_, _, err := h.read(t)

			if err == nil || (tt.want != nil && !errors.Is(err, tt.want)) {
				t.Errorf("read the head = %v, want an error of %s", err, tt.name)
			}
			if len(h.revisions.Sinces) != 0 {
				t.Errorf("pages read from %v, want none", h.revisions.Sinces)
			}
		})
	}
}

func TestReadHead_FindsTheHeadOnTheSecondPage(t *testing.T) {
	t.Parallel()
	h := newHeadHarness(t)
	other := h.storeRevision(t, bytes.Repeat([]byte{0x99}, 16), 0, h.vaultKey)
	deleted := h.storeRevision(t, h.fileID, 0, h.vaultKey)
	deleted.Revision.IsDeleted = true
	head := h.storeRevision(t, h.fileID, 0, h.vaultKey)
	h.revisions.Pages = []note.RevisionPage{
		{Changes: []*note.StoredRevision{nil, {Revision: nil}, other, deleted}, NextSeq: 2, HasMore: true},
		{Changes: []*note.StoredRevision{head}, NextSeq: 3, HasMore: false},
	}

	h.checkHead(t, head.Revision)

	if !slices.Equal(h.revisions.Sinces, []uint64{0, 2}) || !slices.Equal(h.format.CheckPages, []int{1}) {
		t.Errorf("pages read from %v and checked %v, want [0 2] and [1]", h.revisions.Sinces, h.format.CheckPages)
	}
}

func TestReadHead_ReturnsTheErrorOfAPage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		page note.RevisionPage
		err  error
		want error
	}{
		{name: "the read fails", err: errFakeRead, want: errFakeRead},
		{name: "the page goes nowhere", page: note.RevisionPage{NextSeq: 0, HasMore: true}, want: note.ErrPageStuck},
		{name: "no page has the file", page: note.RevisionPage{NextSeq: 1, HasMore: false}, want: transfer.ErrHeadChanged},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newHeadHarness(t)
			h.revisions.Pages, h.revisions.Err = []note.RevisionPage{tt.page}, tt.err

			if _, _, err := h.read(t); !errors.Is(err, tt.want) {
				t.Errorf("read the head = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestReadHead_AcceptsNoHeadItCannotVerifyOrOpen(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change func(t *testing.T, h *headHarness)
		want   error
	}{
		{name: "a changed signature", want: note.ErrUnverified, change: func(t *testing.T, h *headHarness) {
			t.Helper()
			h.revisions.Pages[0].Changes[0].Revision.Signature[0] ^= 0xff
		}},
		{name: "another hash", want: transfer.ErrHeadChanged, change: func(t *testing.T, h *headHarness) {
			t.Helper()
			h.hash = note.Hash([]byte("another guide"))
		}},
		{name: "a key of 3 bytes", want: transfer.ErrHeadChanged, change: func(t *testing.T, h *headHarness) {
			t.Helper()
			meta := h.getMeta()
			meta.Key = []byte{1, 2, 3}
			rev := h.revisions.Pages[0].Changes[0].Revision
			rev.EncryptedMeta = h.sealMeta(t, h.fileID, h.vaultKey, meta)
			h.serve(h.format.Store(rev, 1))
		}},
		{name: "an epoch without a key", want: transfer.ErrHeadChanged, change: func(t *testing.T, h *headHarness) {
			t.Helper()
			h.serve(h.storeRevision(t, h.fileID, 9, h.vaultKey))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newHeadHarness(t)
			tt.change(t, h)

			if _, _, err := h.read(t); !errors.Is(err, tt.want) {
				t.Errorf("read the head = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestReadHead_OpensAHeadOfALaterEpoch(t *testing.T) {
	t.Parallel()
	h := newHeadHarness(t)
	later := [32]byte(bytes.Repeat([]byte{0xa0}, 32))
	h.keys = append(h.keys, vaultlink.VaultKey{Epoch: 1, Key: later[:]})
	head := h.storeRevision(t, h.fileID, 1, later)
	h.serve(head)

	h.checkHead(t, head.Revision)
}

func (h *headHarness) serveShared(t *testing.T, shareID []byte, key [32]byte) *note.Revision {
	t.Helper()
	sealed, err := syncformat.New().SealShareMeta(rand.Reader, key, shareID, h.fileID, 2, h.getMeta())
	if err != nil {
		t.Fatal(err)
	}
	stored := h.format.Store(&note.Revision{
		VaultID: h.remoteID, FileID: h.fileID, EncryptedMeta: sealed, ShareRootID: shareID, Epoch: 2, AuthorKey: h.device, FileVersion: 1,
	}, 1)
	h.serve(stored)
	return stored.Revision
}

func TestReadHead_OpensAHeadOfAShareWithItsKey(t *testing.T) {
	t.Parallel()
	h := newHeadHarness(t)
	shareID, key := bytes.Repeat([]byte{0x66}, 16), [32]byte(bytes.Repeat([]byte{0x40}, 32))
	want := h.serveShared(t, shareID, key)
	h.shares.roots = []share.Root{{ID: shareID, Keys: share.Keys{}.Add(2, key)}}

	h.checkHead(t, want)
}

func TestReadHead_AcceptsNoHeadOfAShareWithoutItsKey(t *testing.T) {
	t.Parallel()
	shareID, key := bytes.Repeat([]byte{0x66}, 16), [32]byte(bytes.Repeat([]byte{0x40}, 32))
	tests := []struct {
		name   string
		change func(h *headHarness)
		want   error
	}{
		{name: "no reader of shares", change: func(h *headHarness) { h.deps.Shares = nil }, want: transfer.ErrHeadChanged},
		{name: "the shares cannot be read", change: func(h *headHarness) { h.shares.err = errFakeRead }, want: errFakeRead},
		{name: "an unknown share", change: func(*headHarness) {}, want: transfer.ErrHeadChanged},
		{name: "no key of the epoch", want: transfer.ErrHeadChanged, change: func(h *headHarness) {
			h.shares.roots = []share.Root{{ID: shareID, Keys: share.Keys{}.Add(0, key)}}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newHeadHarness(t)
			h.serveShared(t, shareID, key)
			tt.change(h)

			if _, _, err := h.read(t); !errors.Is(err, tt.want) {
				t.Errorf("read the head = %v, want %v", err, tt.want)
			}
		})
	}
}
