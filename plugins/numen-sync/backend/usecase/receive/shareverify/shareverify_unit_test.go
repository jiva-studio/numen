package shareverify

import (
	"bytes"
	"crypto/rand"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/receivetest"
)

type verifyHarness struct {
	key    [32]byte
	fileID []byte
	format *receivetest.ShareRevisionFormat
	share  Share
	author []byte
}

func newVerifyHarness(t *testing.T) *verifyHarness {
	t.Helper()
	owner := receivetest.NewPerson(t)
	authors, err := trust.NewAuthors(owner.Chain.Bytes(), owner.Chain.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	h := &verifyHarness{
		key: [32]byte(bytes.Repeat([]byte{1}, 32)), fileID: bytes.Repeat([]byte{4}, 16), format: &receivetest.ShareRevisionFormat{},
		author: owner.Device.Public().Sign,
	}
	h.share = Share{
		RootID: bytes.Repeat([]byte{0x11}, 16), VaultID: bytes.Repeat([]byte{0x22}, 16), Epoch: 0, Authors: authors, Keys: domainshare.Keys{}.Add(0, h.key),
	}
	return h
}

func (h *verifyHarness) newVerifier() *Verifier {
	return NewVerifier(h.format, syncformat.New(), h.share)
}

// makeChange returns a change of a file of the share, signed by the device of the owner.
func (h *verifyHarness) makeChange() *note.SharedRevision {
	meta := []byte("sealed meta")
	metaHash := domainshare.GetMetaHash(meta)
	change := &note.SharedRevision{
		Stored: &note.StoredRevision{Seq: 1, Revision: &note.Revision{
			VaultID: h.share.VaultID, FileID: h.fileID, BlobID: []byte("blob"), EncryptedMeta: meta, ShareRootID: h.share.RootID, AuthorKey: h.author, FileVersion: 1,
		}},
		MetaHash: metaHash[:],
	}
	h.sign(change)
	return change
}

func (h *verifyHarness) sign(change *note.SharedRevision) {
	rev, metaHash := change.Stored.Revision, [32]byte(change.MetaHash)
	rev.Signature = receivetest.Sign(rev.AuthorKey, h.format.GetShareRevisionMessage(rev, metaHash))
	id := h.format.GetShareRevisionID(rev, metaHash)
	change.Stored.ID = id[:]
}

func TestVerify_AcceptsAChangeOfTheShareAndOneOfAFileThatLeftIt(t *testing.T) {
	t.Parallel()
	h := newVerifyHarness(t)
	left := h.makeChange()
	left.HasLeft, left.Stored.Revision.ShareRootID, left.Stored.Revision.EncryptedMeta = true, nil, nil
	h.sign(left)

	if err := h.newVerifier().Verify(h.makeChange()); err != nil {
		t.Errorf("a change of the share: %v", err)
	}
	if err := h.newVerifier().Verify(left); err != nil {
		t.Errorf("a file that left the share: %v", err)
	}
}

func TestVerify_AcceptsNoChangeOfAnotherAuthorVaultOrShare(t *testing.T) {
	t.Parallel()
	stranger := receivetest.NewPerson(t).Device.Public().Sign
	tests := []struct {
		name     string
		change   func(h *verifyHarness, change *note.SharedRevision)
		isSigned bool
	}{
		{name: "a meta hash of 3 bytes", change: func(_ *verifyHarness, change *note.SharedRevision) { change.MetaHash = []byte{1, 2, 3} }},
		{name: "the hash of another meta", isSigned: true, change: func(_ *verifyHarness, change *note.SharedRevision) {
			change.MetaHash = bytes.Repeat([]byte{0xff}, 32)
		}},
		{name: "a signature of 3 bytes", change: func(_ *verifyHarness, change *note.SharedRevision) {
			change.Stored.Revision.Signature = []byte{1, 2, 3}
		}},
		{name: "a changed signature", change: func(_ *verifyHarness, change *note.SharedRevision) { change.Stored.Revision.Signature[0] ^= 0xff }},
		{name: "another id", change: func(_ *verifyHarness, change *note.SharedRevision) { change.Stored.ID = bytes.Repeat([]byte{0xee}, 32) }},
		{name: "a device of another person", isSigned: true, change: func(_ *verifyHarness, change *note.SharedRevision) {
			change.Stored.Revision.AuthorKey = stranger
		}},
		{name: "another vault", isSigned: true, change: func(_ *verifyHarness, change *note.SharedRevision) {
			change.Stored.Revision.VaultID = bytes.Repeat([]byte{0x99}, 16)
		}},
		{name: "another share", isSigned: true, change: func(_ *verifyHarness, change *note.SharedRevision) {
			change.Stored.Revision.ShareRootID = bytes.Repeat([]byte{0x77}, 16)
		}},
		{name: "a file that left and is of the share", isSigned: true, change: func(_ *verifyHarness, change *note.SharedRevision) { change.HasLeft = true }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newVerifyHarness(t)
			change := h.makeChange()
			tt.change(h, change)
			if tt.isSigned {
				h.sign(change)
			}

			if err := h.newVerifier().Verify(change); !errors.Is(err, errUnverified) {
				t.Errorf("verify = %v, want %v", err, errUnverified)
			}
		})
	}
}

func TestVerify_ReturnsTheErrorOfTheFormat(t *testing.T) {
	t.Parallel()
	h := newVerifyHarness(t)
	h.format.CheckRevErr = errors.New("a malformed revision")

	if err := h.newVerifier().Verify(h.makeChange()); !errors.Is(err, h.format.CheckRevErr) {
		t.Errorf("verify = %v, want %v", err, h.format.CheckRevErr)
	}
}

func TestVerify_ReportsARollbackForAnEpochPastTheLog(t *testing.T) {
	t.Parallel()
	h := newVerifyHarness(t)
	change := h.makeChange()
	change.Stored.Revision.Epoch = 1
	h.sign(change)

	if err := h.newVerifier().Verify(change); !errors.Is(err, domainshare.ErrRolledBack) {
		t.Errorf("verify = %v, want %v", err, domainshare.ErrRolledBack)
	}
}

func (h *verifyHarness) sealMeta(t *testing.T, path string, key []byte) *note.Revision {
	t.Helper()
	sealed, err := syncformat.New().SealShareMeta(rand.Reader, h.key, h.share.RootID, h.fileID, 0, note.Meta{Path: path, Hash: note.Hash([]byte("a")), Key: key})
	if err != nil {
		t.Fatal(err)
	}
	return &note.Revision{FileID: h.fileID, EncryptedMeta: sealed}
}

func TestOpenMeta_OpensTheMetaWithTheKeyOfTheEpoch(t *testing.T) {
	t.Parallel()
	h := newVerifyHarness(t)

	meta, isOpen := h.newVerifier().OpenMeta(h.sealMeta(t, "Food/Shopping list.md", bytes.Repeat([]byte{5}, 32)))

	if !isOpen || meta.Path != "Food/Shopping list.md" {
		t.Errorf("meta = (%+v, %v), want the one of the shopping list", meta, isOpen)
	}
}

func TestOpenMeta_OpensNoMetaAShareMayNotWrite(t *testing.T) {
	t.Parallel()
	h := newVerifyHarness(t)
	fileKey := bytes.Repeat([]byte{5}, 32)
	otherEpoch := h.sealMeta(t, "Note.md", fileKey)
	otherEpoch.Epoch = 1
	tests := map[string]*note.Revision{
		"an epoch without a key":      otherEpoch,
		"a meta that does not open":   {FileID: h.fileID, EncryptedMeta: []byte("not-valid-aead")},
		"a file key of 3 bytes":       h.sealMeta(t, "Short.md", []byte{1, 2, 3}),
		"a path out of the folder":    h.sealMeta(t, "../escape.md", fileKey),
		"a path in the folder .numen": h.sealMeta(t, ".numen/internal.md", fileKey),
	}
	for name, rev := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if meta, isOpen := h.newVerifier().OpenMeta(rev); isOpen {
				t.Errorf("meta = %+v, want none", meta)
			}
		})
	}
}
