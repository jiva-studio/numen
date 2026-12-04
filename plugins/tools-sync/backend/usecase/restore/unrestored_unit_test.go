package restore

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	domainrestore "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

type fakeUnrestored struct {
	files    []domainrestore.UnrestoredFile
	readErr  error
	writeErr error
	writes   int
}

func (u *fakeUnrestored) ReadUnrestoredFiles(context.Context, domain.VaultID) ([]domainrestore.UnrestoredFile, error) {
	return slices.Clone(u.files), u.readErr
}

func (u *fakeUnrestored) WriteUnrestoredFiles(_ context.Context, _ domain.VaultID, files []domainrestore.UnrestoredFile) error {
	if u.writeErr != nil {
		return u.writeErr
	}
	u.writes++
	u.files = slices.Clone(files)
	return nil
}

func (f *restoreFixture) addLostFile(t *testing.T) transfer.FileRecord {
	t.Helper()
	f.addAbsentFile("Books/Guide.pdf", "guide-hash", true)
	record := transfer.FileRecord{FileID: makeTestID(0x10), Path: "Books/Guide.pdf", BaseHash: "guide-hash", HeadRev: makeTestID(0x92), Version: 3}
	f.state.records = []transfer.FileRecord{record}
	return record
}

func TestRecoverVault_ReplacesTheEarlierEntryOfALostFileAndKeepsTheOthers(t *testing.T) {
	t.Parallel()
	f := newRestoreFixture(t)
	record := f.addLostFile(t)
	other := domainrestore.UnrestoredFile{FileID: makeTestID(0x30), Path: "Books/Receipt.pdf", HeadRev: makeTestID(0x94), RecordedAt: 1}
	f.lost.files = []domainrestore.UnrestoredFile{other, {FileID: record.FileID, Path: "Books/Old.pdf", HeadRev: makeTestID(0x95), RecordedAt: 2}}

	if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err != nil {
		t.Fatal(err)
	}

	want := []domainrestore.UnrestoredFile{other, {FileID: record.FileID, Path: "Books/Guide.pdf", HeadRev: record.HeadRev, RecordedAt: f.now.Unix()}}
	if !slices.EqualFunc(f.lost.files, want, isSameUnrestored) {
		t.Errorf("unrestored files = %+v, want %+v", f.lost.files, want)
	}
	f.checkRecoveryFinished(t)
}

func TestRecoverVault_RecordsAnAbsentFileWhoseBodyTheServerLost(t *testing.T) {
	t.Parallel()
	f := newRestoreFixture(t)
	record := f.addLostFile(t)
	blobID := makeTestID(0x20)
	head := f.newSignedRevision(t, f.key0, 0, record.FileID, nil, blobID, 3, "Books/Guide.pdf", "guide-hash", false)
	f.state.records[0].HeadRev = head.ID
	f.revisions.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{head}}}
	f.blobs.fn = func(_ []byte, ids [][]byte) ([]transfer.BlobLocation, error) {
		out := make([]transfer.BlobLocation, len(ids))
		for i, id := range ids {
			out[i] = transfer.BlobLocation{BlobID: id, IsFound: false}
		}
		return out, nil
	}

	if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err != nil {
		t.Fatal(err)
	}

	want := []domainrestore.UnrestoredFile{{FileID: record.FileID, Path: "Books/Guide.pdf", HeadRev: head.ID, RecordedAt: f.now.Unix(), ServerRev: head.ID, ServerVersion: 3}}
	if !slices.EqualFunc(f.lost.files, want, isSameUnrestored) {
		t.Errorf("unrestored files = %+v, want %+v", f.lost.files, want)
	}
}

func TestRecoverVault_WritesNoUnrestoredFilesWhenEveryFileIsSent(t *testing.T) {
	t.Parallel()
	f := newRestoreFixture(t)
	f.addLocalFile("Shopping list.md", []byte("milk"), 4)
	f.state.records = []transfer.FileRecord{{FileID: makeTestID(0x12), Path: "Shopping list.md", BaseHash: note.Hash([]byte("milk")), HeadRev: makeTestID(0x93), Version: 1}}

	if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err != nil {
		t.Fatal(err)
	}

	if f.lost.writes != 0 {
		t.Errorf("writes of the unrestored files = %d, want none", f.lost.writes)
	}
}

func TestRecoverVault_ReturnsTheErrorOfTheUnrestoredFilesWithTheFileStillPending(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		set  func(u *fakeUnrestored, err error)
	}{
		{name: "read", set: func(u *fakeUnrestored, err error) { u.readErr = err }},
		{name: "write", set: func(u *fakeUnrestored, err error) { u.writeErr = err }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newRestoreFixture(t)
			record := f.addLostFile(t)
			wantErr := errors.New("store unreadable")
			tc.set(f.lost, wantErr)

			if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); !errors.Is(err, wantErr) {
				t.Fatalf("err = %v, want %v", err, wantErr)
			}

			if f.state.link.Recovery == nil || len(f.state.link.Recovery.Pending) != 1 || !slices.Equal(f.state.link.Recovery.Pending[0], record.FileID) {
				t.Errorf("recovery = %+v, want Books/Guide.pdf still pending", f.state.link.Recovery)
			}
		})
	}
}

func isSameUnrestored(a, b domainrestore.UnrestoredFile) bool {
	return slices.Equal(a.FileID, b.FileID) && a.Path == b.Path && slices.Equal(a.HeadRev, b.HeadRev) && a.RecordedAt == b.RecordedAt &&
		slices.Equal(a.ServerRev, b.ServerRev) && a.ServerVersion == b.ServerVersion
}

func TestRecoverVault_RecordsTheOlderServerHeadOfAnAbsentFile(t *testing.T) {
	t.Parallel()
	f := newRestoreFixture(t)
	record := f.addLostFile(t)
	head := f.newSignedRevision(t, f.key0, 0, record.FileID, nil, makeTestID(0x21), 2, "Books/Guide.pdf", "older-guide-hash", false)
	f.revisions.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{head}}}

	if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err != nil {
		t.Fatal(err)
	}

	want := []domainrestore.UnrestoredFile{{FileID: record.FileID, Path: "Books/Guide.pdf", HeadRev: record.HeadRev, RecordedAt: f.now.Unix(), ServerRev: head.ID, ServerVersion: 2}}
	if !slices.EqualFunc(f.lost.files, want, isSameUnrestored) {
		t.Errorf("unrestored files = %+v, want %+v", f.lost.files, want)
	}
}
