package pull

import (
	"context"
	"crypto/rand"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/blobseal"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/digest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/pulltest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/upload"
)

// memReservations keeps the open multipart reservations by blob id, as the sync server does.
type memReservations struct{ open map[string]bool }

func (m *memReservations) Start(_ context.Context, vault []byte, _ int64) (transfer.Upload, error) {
	id := []byte{0xb1, byte((len(m.open) + 1) & 0xff)}
	m.open[string(id)] = true
	return transfer.Upload{Vault: vault, URL: "", ExpiresAt: time.Time{}, Blob: id, PartSize: 16 << 20, PartCount: 5, Done: nil}, nil
}

func (m *memReservations) Resume(_ context.Context, vault, blob []byte) (transfer.Upload, error) {
	if !m.open[string(blob)] {
		return transfer.Upload{}, transfer.ErrUploadGone
	}
	return transfer.Upload{Vault: vault, URL: "", ExpiresAt: time.Time{}, Blob: blob, PartSize: 16 << 20, PartCount: 5, Done: []int{1, 2}}, nil
}

func (m *memReservations) PutPart(context.Context, transfer.Upload, int, []byte) error { return nil }

func (m *memReservations) Finish(context.Context, transfer.Upload) error { return nil }

func (m *memReservations) Abort(_ context.Context, up transfer.Upload) error {
	delete(m.open, string(up.Blob))
	return nil
}

type memUploadEntries struct{ entries []transfer.UploadEntry }

func (m *memUploadEntries) ReadUploads(context.Context, domain.VaultID) ([]transfer.UploadEntry, error) {
	return slices.Clone(m.entries), nil
}

func (m *memUploadEntries) WriteUploads(_ context.Context, _ domain.VaultID, entries []transfer.UploadEntry) error {
	m.entries = slices.Clone(entries)
	return nil
}

func TestPullDropsTheUploadOfANewFileWhenItsPathGetsAFileID(t *testing.T) {
	w := pulltest.NewWorld(t)
	server := &memReservations{open: map[string]bool{string([]byte{0xb1, 1}): true}}
	entries := &memUploadEntries{entries: []transfer.UploadEntry{{
		Version: 1, FileID: pulltest.MakeFileID(0x0a), Path: "Lectures/Gita.md", PlainSize: 80 << 20, PlainHash: "local-hash", MTime: 1,
		ParentRev: nil, BlobID: []byte{0xb1, 1}, PartSize: 16 << 20, PartCount: 5, StoredSize: 80 << 20,
		Salt: make([]byte, 16), SealedKey: []byte("sealed-key"), PartsDone: 2, StoredHashState: nil,
	}}}
	deps := newDeps(w)
	deps.Uploads = upload.NewUploadFile(upload.Deps{
		Uploads: server, Cipher: blobseal.Cipher{}, Entries: entries, Crypto: w.Crypto, Host: w.Host, Random: rand.Reader, Digests: digest.Sha256{},
	})
	pulled, _ := w.MakeRevision(t, 1, pulltest.MakeFileID(0x0b), 1, "Lectures/Gita.md", []byte("# Gita"))
	w.Revisions.Pages = []note.RevisionPage{{Changes: []*note.StoredRevision{pulled}, NextSeq: 1, HasMore: false, HeadSeq: 1}}

	result, err := NewPullChanges(deps).Execute(t.Context(), w.Input)

	if err != nil {
		t.Fatal(err)
	}
	if result.Verdict != restore.Same || !slices.Equal(result.Applied, []string{"Lectures/Gita.md"}) {
		t.Fatalf("result = %+v, want Lectures/Gita.md applied", result)
	}
	if len(entries.entries) != 0 {
		t.Errorf("upload entries after a pull gave Lectures/Gita.md a file id = %d, want none", len(entries.entries))
	}
	if len(server.open) != 0 {
		t.Errorf("open multipart reservations after a pull gave Lectures/Gita.md a file id = %d, want none", len(server.open))
	}
}
